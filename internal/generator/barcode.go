package generator

import (
	"strings"

	"github.com/johnfercher/maroto/v2/pkg/components/code"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

func barcodeColumn(size int, value string, cellStyle *props.Cell) core.Col {
	value = strings.TrimSpace(value)
	return code.NewBarCol(size, value, props.Barcode{
		Percent:    78,
		Proportion: props.Proportion{Width: 3.5, Height: 1},
		Center:     true,
	}).WithStyle(cellStyle)
}
