package generator

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/johnfercher/maroto/v2"
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/page"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/config"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/border"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontfamily"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"

	"excel-to-pdf-label/internal/model"
)

const (
	pageWidth  = 100.0
	pageHeight = 150.0
)

// GeneratePDF writes one 10x15 cm shipping label per carton in each order.
// The Code 128 barcode contains the sales order number.
func GeneratePDF(orders []model.Order, outputPath string) error {
	if len(orders) == 0 {
		return fmt.Errorf("cannot generate labels: no orders to print")
	}
	if strings.TrimSpace(outputPath) == "" {
		return fmt.Errorf("output path cannot be empty")
	}

	pages := make([]core.Page, 0)
	for orderIndex, order := range orders {
		cartonCount, err := parseCartonCount(order.QtyCTN)
		if err != nil {
			return fmt.Errorf("order %q (row %d): %w", order.NoSO, orderIndex+1, err)
		}
		if strings.TrimSpace(order.NoSO) == "" {
			return fmt.Errorf("order at row %d has an empty no_so; required for the barcode", orderIndex+1)
		}

		for cartonNumber := 1; cartonNumber <= cartonCount; cartonNumber++ {
			pages = append(pages, newLabelPage(order, cartonNumber, cartonCount))
		}
	}

	pdf := maroto.New(config.NewBuilder().
		WithDimensions(pageWidth, pageHeight).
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

func newLabelPage(order model.Order, cartonNumber, cartonCount int) core.Page {
	pageStyle := &props.Cell{
		BorderType:      border.Full,
		BorderThickness: 0.2,
	}

	header := row.New(7).Add(
		cell(3, "SHIP ORIGIN", 7, fontstyle.Bold, align.Center, pageStyle),
		cell(5, "DATE: "+order.TglSO, 7, fontstyle.Bold, align.Center, pageStyle),
		cell(4, "DEST:", 7, fontstyle.Bold, align.Center, pageStyle),
	)
	originAndDestination := row.New(34).Add(
		cell(3, order.Entitas, 15, fontstyle.Bold, align.Center, pageStyle),
		cell(9, order.NamaOutlet, 26, fontstyle.Bold, align.Center, pageStyle),
	)
	orderAndCarton := row.New(10).Add(
		cell(7, "PO # "+order.NoSO, 10, fontstyle.Bold, align.Center, pageStyle),
		cell(5, "CTN # from", 10, fontstyle.Bold, align.Center, pageStyle),
	)
	barcodeAndCount := row.New(42).Add(
		barcodeColumn(7, order.NoSO, pageStyle),
		cell(5, fmt.Sprintf("%d/%d", cartonNumber, cartonCount), 28, fontstyle.Normal, align.Center, pageStyle),
	)
	productAndQuantityHeader := row.New(11).Add(
		cell(8, "Nama Produk", 11, fontstyle.Bold, align.Center, pageStyle),
		cell(4, "Qty", 11, fontstyle.Bold, align.Center, pageStyle),
	)
	productAndQuantity := row.New(46).Add(
		cell(8, order.Produk, 22, fontstyle.Normal, align.Center, pageStyle),
		cell(4, order.QtyKirim, 26, fontstyle.Normal, align.Center, pageStyle),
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

func cell(width int, value string, size float64, style fontstyle.Type, alignment align.Type, cellStyle *props.Cell) core.Col {
	return col.New(width).
		Add(text.New(value, props.Text{
			Family: fontfamily.Arial,
			Style:  style,
			Size:   size,
			Align:  alignment,
		})).
		WithStyle(cellStyle)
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
