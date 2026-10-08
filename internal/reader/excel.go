package reader

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"excel-to-pdf-label/internal/model"
)

var requiredHeaders = []string{
	"entitas",
	"no_so",
	"tgl_so",
	"NAMA OUTLET",
	"PRODUK",
	"PACK/CTN",
	"QTY KIRIM",
	"QTY CTN",
}

// ReadOrders reads order rows from the first worksheet in an Excel workbook.
func ReadOrders(path string) ([]model.Order, error) {
	orders := make([]model.Order, 0)
	err := ReadOrderChunks(path, 500, func(chunk []model.Order) error {
		orders = append(orders, chunk...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return orders, nil
}

// ReadOrderChunks streams orders from the first worksheet in bounded chunks.
func ReadOrderChunks(path string, chunkSize int, consume func([]model.Order) error) (returnErr error) {
	if chunkSize < 1 {
		return fmt.Errorf("chunk size must be greater than zero")
	}
	if consume == nil {
		return fmt.Errorf("order chunk callback cannot be nil")
	}

	file, err := excelize.OpenFile(path, excelize.Options{
		ShortDatePattern: "dd/mm/yyyy",
	})
	if err != nil {
		return fmt.Errorf("open Excel file %q: %w", path, err)
	}
	defer file.Close()

	sheets := file.GetSheetList()
	if len(sheets) == 0 {
		return fmt.Errorf("Excel file %q has no worksheets", path)
	}

	rows, err := file.Rows(sheets[0])
	if err != nil {
		return fmt.Errorf("open worksheet %q: %w", sheets[0], err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			returnErr = errors.Join(returnErr, fmt.Errorf("close worksheet %q: %w", sheets[0], err))
		}
	}()

	workbookProps, err := file.GetWorkbookProps()
	if err != nil {
		return fmt.Errorf("read workbook properties: %w", err)
	}
	use1904DateSystem := workbookProps.Date1904 != nil && *workbookProps.Date1904

	if !rows.Next() {
		if err := rows.Error(); err != nil {
			return fmt.Errorf("read worksheet %q: %w", sheets[0], err)
		}
		return fmt.Errorf("worksheet %q is empty", sheets[0])
	}
	headerRow, err := rows.Columns(excelize.Options{ShortDatePattern: "dd/mm/yyyy"})
	if err != nil {
		return fmt.Errorf("read headers from worksheet %q: %w", sheets[0], err)
	}
	columns, err := mapHeaders(headerRow)
	if err != nil {
		return fmt.Errorf("worksheet %q: %w", sheets[0], err)
	}

	orders := make([]model.Order, 0, chunkSize)
	rowIndex := 1
	for rows.Next() {
		rowIndex++
		row, err := rows.Columns(excelize.Options{ShortDatePattern: "dd/mm/yyyy"})
		if err != nil {
			return fmt.Errorf("read worksheet %q, row %d: %w", sheets[0], rowIndex, err)
		}

		values := make([]string, len(requiredHeaders))
		isBlank := true
		for columnIndex, header := range requiredHeaders {
			if cellIndex := columns[header]; cellIndex < len(row) {
				values[columnIndex] = strings.TrimSpace(row[cellIndex])
				if values[columnIndex] != "" {
					isBlank = false
				}
			}
		}
		if isBlank {
			continue
		}
		if isZeroQuantity(values[6]) {
			continue
		}

		orderDate, err := normalizeExcelDate(values[2], use1904DateSystem)
		if err != nil {
			return fmt.Errorf("worksheet %q, row %d, tgl_so: %w", sheets[0], rowIndex, err)
		}

		orders = append(orders, model.Order{
			Entitas:    values[0],
			NoSO:       values[1],
			TglSO:      orderDate,
			NamaOutlet: values[3],
			Produk:     values[4],
			PackPerCTN: values[5],
			QtyKirim:   values[6],
			QtyCTN:     values[7],
		})
		if len(orders) == chunkSize {
			if err := consume(orders); err != nil {
				return fmt.Errorf("process worksheet %q through row %d: %w", sheets[0], rowIndex, err)
			}
			orders = make([]model.Order, 0, chunkSize)
		}
	}
	if err := rows.Error(); err != nil {
		return fmt.Errorf("read worksheet %q: %w", sheets[0], err)
	}
	if len(orders) > 0 {
		if err := consume(orders); err != nil {
			return fmt.Errorf("process final worksheet chunk: %w", err)
		}
	}

	return nil
}

func normalizeExcelDate(value string, use1904DateSystem bool) (string, error) {
	dateSerial, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return value, nil
	}
	date, err := excelize.ExcelDateToTime(dateSerial, use1904DateSystem)
	if err != nil {
		return "", fmt.Errorf("invalid Excel date serial %q: %w", value, err)
	}
	return date.Format("02/01/2006"), nil
}

func isZeroQuantity(value string) bool {
	quantity, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return err == nil && quantity == 0
}

func mapHeaders(row []string) (map[string]int, error) {
	columns := make(map[string]int, len(requiredHeaders))
	for index, cell := range row {
		header := normalizeHeader(cell)
		if header == "" {
			continue
		}
		if _, exists := columns[header]; exists {
			return nil, fmt.Errorf("duplicate header %q", cell)
		}
		columns[header] = index
	}

	missing := make([]string, 0)
	for _, header := range requiredHeaders {
		if _, exists := columns[header]; !exists {
			missing = append(missing, header)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required headers: %s", strings.Join(missing, ", "))
	}

	return columns, nil
}

func normalizeHeader(header string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(header)), " ")
}
