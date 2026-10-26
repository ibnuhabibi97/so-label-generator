package generator

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/johnfercher/maroto/v2"
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/page"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/config"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/border"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontfamily"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/consts/orientation"
	"github.com/johnfercher/maroto/v2/pkg/consts/pagesize"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"

	"excel-to-pdf-label/internal/model"
)

const (
	layoutScale = 1.98
)

// GeneratePDF writes one A4 shipping label per carton in each order.
// The Code 128 barcode contains the sales order number.
func GeneratePDF(orders []model.Order, outputPath string) error {
	if len(orders) == 0 {
		return fmt.Errorf("cannot generate labels: no orders to print")
	}
	if strings.TrimSpace(outputPath) == "" {
		return fmt.Errorf("output path cannot be empty")
	}

	totalSOCtn := 0
	for _, o := range orders {
		count, _ := parseCartonCount(o.QtyCTN)
		totalSOCtn += count
	}

	pages := make([]core.Page, 0)
	currentCarton := 1
	for orderIndex, order := range orders {
		cartonCount, labelDate, err := validateOrder(order, orderIndex)
		if err != nil {
			return err
		}

		for i := 0; i < cartonCount; i++ {
			pages = append(pages, newLabelPage(order, labelDate, currentCarton, totalSOCtn))
			currentCarton++
		}
	}
	return writePDFPages(pages, outputPath)
}

// GeneratePDFChunks writes PDF parts containing at most maxPages labels each.
// A single order with more cartons than maxPages is split without resetting its carton numbering.
func GeneratePDFChunks(orders []model.Order, outputDirectory string, maxPages int, onChunk func(chunkNumber, pageCount int)) ([]string, error) {
	if len(orders) == 0 {
		return nil, fmt.Errorf("cannot generate labels: no orders to print")
	}
	if strings.TrimSpace(outputDirectory) == "" {
		return nil, fmt.Errorf("output directory cannot be empty")
	}
	if maxPages < 1 {
		return nil, fmt.Errorf("maximum pages per chunk must be greater than zero")
	}
	if err := os.MkdirAll(outputDirectory, 0o755); err != nil {
		return nil, fmt.Errorf("create chunk directory %q: %w", outputDirectory, err)
	}

	totalSOCtn := 0
	for _, o := range orders {
		count, _ := parseCartonCount(o.QtyCTN)
		totalSOCtn += count
	}

	paths := make([]string, 0)
	pages := make([]core.Page, 0, maxPages)
	flush := func() error {
		if len(pages) == 0 {
			return nil
		}
		path := filepath.Join(outputDirectory, fmt.Sprintf("labels-%06d.pdf", len(paths)+1))
		if err := writePDFPages(pages, path); err != nil {
			return err
		}
		paths = append(paths, path)
		if onChunk != nil {
			onChunk(len(paths), len(pages))
		}
		pages = make([]core.Page, 0, maxPages)
		return nil
	}

	currentCarton := 1
	for orderIndex, order := range orders {
		cartonCount, labelDate, err := validateOrder(order, orderIndex)
		if err != nil {
			return nil, err
		}
		for i := 0; i < cartonCount; i++ {
			if len(pages) == maxPages {
				if err := flush(); err != nil {
					return nil, err
				}
			}
			pages = append(pages, newLabelPage(order, labelDate, currentCarton, totalSOCtn))
			currentCarton++
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return paths, nil
}

func validateOrder(order model.Order, orderIndex int) (int, string, error) {
	cartonCount, err := parseCartonCount(order.QtyCTN)
	if err != nil {
		return 0, "", fmt.Errorf("order %q (row %d): %w", order.NoSO, orderIndex+1, err)
	}
	if strings.TrimSpace(order.NoSO) == "" {
		return 0, "", fmt.Errorf("order at row %d has an empty no_so; required for the barcode", orderIndex+1)
	}
	labelDate, err := formatLabelDate(order.TglSO)
	if err != nil {
		return 0, "", fmt.Errorf("order %q (row %d): %w", order.NoSO, orderIndex+1, err)
	}
	return cartonCount, labelDate, nil
}

func writePDFPages(pages []core.Page, outputPath string) error {
	pdf := maroto.New(config.NewBuilder().
		WithPageSize(pagesize.A4).
		WithOrientation(orientation.Vertical).
		WithLeftMargin(0).
		WithRightMargin(0).
		WithTopMargin(0).
		WithBottomMargin(0).
		WithSequentialMode().
		Build())
	pdf.AddPages(pages...)

	document, err := pdf.Generate()
	if err != nil {
		return fmt.Errorf("generate labels PDF: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := document.Save(outputPath); err != nil {
		return fmt.Errorf("save labels PDF %q: %w", outputPath, err)
	}
	return nil
}

func newLabelPage(order model.Order, labelDate string, cartonNumber, totalSOCtn int) core.Page {
	pageStyle := &props.Cell{
		BorderType:      border.Full,
		BorderThickness: 0.2,
	}

	header := row.New(scaled(7)).Add(
		cell(4, "SHIP ORIGIN", scaled(7), fontstyle.Bold, pageStyle),
		cell(4, "DATE: "+labelDate, scaled(7), fontstyle.Bold, pageStyle),
		cell(4, "DEST:", scaled(7), fontstyle.Bold, pageStyle),
	)
	originAndDestination := row.New(scaled(34)).Add(
		cell(4, order.GetEntityCode(), scaled(15), fontstyle.Bold, pageStyle),
		cell(8, order.NamaOutlet, scaled(36), fontstyle.Bold, pageStyle),
	)
	orderAndCarton := row.New(scaled(10)).Add(
		cell(7, "PO # "+order.NoSO, scaled(10), fontstyle.Bold, pageStyle),
		cell(5, "CTN # from", scaled(10), fontstyle.Bold, pageStyle),
	)
	barcodeAndCount := row.New(scaled(42)).Add(
		barcodeColumn(7, order.NoSO, pageStyle),
		cell(5, fmt.Sprintf("%d/%d", cartonNumber, totalSOCtn), scaled(40), fontstyle.Bold, pageStyle),
	)
	productAndQuantityHeader := row.New(scaled(11)).Add(
		cell(8, "Nama Produk", scaled(11), fontstyle.Bold, pageStyle),
		cell(4, "Qty", scaled(11), fontstyle.Bold, pageStyle),
	)
	productAndQuantity := row.New(scaled(46)).Add(
		cell(8, order.Produk, scaled(36), fontstyle.Normal, pageStyle),
		cell(4, order.PackPerCTN, scaled(40), fontstyle.Bold, pageStyle),
	)

	return page.New().Add(
		header,
		originAndDestination,
		orderAndCarton,
		barcodeAndCount,
		productAndQuantityHeader,
		productAndQuantity,
	)
}

func cell(width int, value string, size float64, style fontstyle.Type, cellStyle *props.Cell) core.Col {
	return col.New(width).
		Add(&centeredText{
			value: value,
			prop: props.Text{
				Family: fontfamily.Arial,
				Style:  style,
				Size:   size,
				Align:  align.Center,
			},
		}).
		WithStyle(cellStyle)
}

func scaled(value float64) float64 {
	return value * layoutScale
}

func formatLabelDate(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}

	layouts := []string{
		"2006-01-02",
		"2006/01/02",
		"02/01/2006",
		"2/1/2006",
		"02-01-2006",
		"2-1-2006",
		"02-Jan-2006",
		"2-Jan-2006",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"02/01/2006 15:04:05",
		"02/01/2006 15:04",
		time.RFC3339,
	}
	for _, layout := range layouts {
		date, err := time.Parse(layout, value)
		if err == nil {
			return date.Format("02/01/2006"), nil
		}
	}

	return "", fmt.Errorf("invalid tgl_so %q: expected a recognizable date", value)
}

func parseCartonCount(value string) (int, error) {
	number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0, fmt.Errorf("invalid QTY CTN %q: expected a whole number", value)
	}
	maxInt := float64(int(^uint(0) >> 1))
	if math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number || number >= maxInt {
		return 0, fmt.Errorf("invalid QTY CTN %q: expected a whole number", value)
	}
	if number < 1 {
		return 0, fmt.Errorf("invalid QTY CTN %q: must be greater than zero", value)
	}
	return int(number), nil
}

// SanitizeFilename mengganti karakter tidak aman untuk nama file (/ \ : * ? " < > | dan kontrol <32) jadi "_", trim spasi, fallback "_" jika kosong.
// ponytail: sanitasi sederhana; upgrade ke pembatasan panjang/ reserved names Windows jika diperlukan.
func SanitizeFilename(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "_"
	}
	var b strings.Builder
	for _, r := range s {
		if r < 32 || strings.ContainsRune("/\\:*?\"<>|", r) {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
	}
	res := strings.TrimSpace(b.String())
	if res == "" {
		return "_"
	}
	return res
}
