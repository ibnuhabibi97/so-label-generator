package generator

import (
	"github.com/johnfercher/go-tree/node"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/core/entity"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

type centeredText struct {
	value string
	prop  props.Text
}

func (t *centeredText) GetStructure() *node.Node[core.Structure] {
	return node.New(core.Structure{
		Type:    "text",
		Value:   t.value,
		Details: t.prop.ToMap(),
	})
}

func (t *centeredText) GetHeight(provider core.Provider, cell *entity.Cell) float64 {
	lines := provider.GetLinesQuantity(t.value, &t.prop, cell.Width-t.prop.Left-t.prop.Right)
	if lines < 1 {
		lines = 1
	}
	fontHeight := provider.GetFontHeight(&props.Font{
		Family: t.prop.Family,
		Style:  t.prop.Style,
		Size:   t.prop.Size,
		Color:  t.prop.Color,
	})
	return float64(lines)*fontHeight + float64(lines-1)*t.prop.VerticalPadding
}

func (t *centeredText) Render(provider core.Provider, cell *entity.Cell) {
	lines := provider.GetLinesQuantity(t.value, &t.prop, cell.Width-t.prop.Left-t.prop.Right)
	if lines < 1 {
		lines = 1
	}
	fontHeight := provider.GetFontHeight(&props.Font{
		Family: t.prop.Family,
		Style:  t.prop.Style,
		Size:   t.prop.Size,
		Color:  t.prop.Color,
	})
	textHeight := float64(lines)*fontHeight + float64(lines-1)*t.prop.VerticalPadding
	t.prop.Top = max(0, (cell.Height-textHeight)/2)
	provider.AddText(t.value, cell, &t.prop)
}

func (t *centeredText) SetConfig(config *entity.Config) {
	t.prop.MakeValid(config.DefaultFont)
}
