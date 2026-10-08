package generator

import (
	"strings"

	"github.com/johnfercher/maroto/v2/pkg/components/code"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

func barcodeColumn(size int, value string, cellStyle *props.Cell) core.Col {
	return code.NewBarCol(size, strings.TrimSpace(value), props.Barcode{
		Percent:    95,
		Proportion: props.Proportion{Width: 3.5, Height: 1},
		Center:     true,
	}).WithStyle(cellStyle)
}
