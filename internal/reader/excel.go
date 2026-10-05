package reader

import (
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
	file, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("open Excel file %q: %w", path, err)
	}
	defer file.Close()

	sheets := file.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("Excel file %q has no worksheets", path)
	}

	rows, err := file.GetRows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("read worksheet %q: %w", sheets[0], err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("worksheet %q is empty", sheets[0])
	}

	columns, err := mapHeaders(rows[0])
	if err != nil {
		return nil, fmt.Errorf("worksheet %q: %w", sheets[0], err)
	}

	orders := make([]model.Order, 0, len(rows)-1)
	for _, row := range rows[1:] {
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

		orders = append(orders, model.Order{
			Entitas:    values[0],
			NoSO:       values[1],
			TglSO:      values[2],
			NamaOutlet: values[3],
			Produk:     values[4],
			PackPerCTN: values[5],
			QtyKirim:   values[6],
			QtyCTN:     values[7],
		})
	}

	return orders, nil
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
