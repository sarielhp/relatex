package paintmodel

import "strings"

// MixedInk stands for the ink of a cell whose text spans differ: no PDF paint is that ink, so nothing binds to it.
const MixedInk = "mixed"

type gridInkCell struct {
	sourceCell int64
	numbered   bool
	colors     []string
}

// Inks are the inks each PDF atom of a rich table must paint, from the grid alone (it is bound by the proof's
// digest). A glyph paints the fill the collector read where it was painted (its `color`, #rrggbb, black
// included), else its cell's text spans' fill (a cell with none, a math or graphic cell, the table's one ink, as
// TableInk). A rule paints the fill its rule_paint record names (the rule's `color`, black that of a black box; a rule the collector recorded
// without one is black; one it cannot record, with no flow owner and slot, the table's ink). "" is black.
type Inks struct {
	table string
	cells map[int64]string
}

func inksFromCells(table string, cells []gridInkCell) *Inks {
	byCell := map[int64]string{}
	for _, cell := range cells {
		if !cell.numbered {
			continue
		}
		if ink, found := cellInk(cell); found {
			byCell[cell.sourceCell] = ink
		}
	}
	return &Inks{table: table, cells: byCell}
}

// cellInk is the one fill of a cell's text spans, and whether it has any text.
func cellInk(cell gridInkCell) (string, bool) {
	seen := map[string]bool{}
	for _, color := range cell.colors {
		seen[color] = true
	}
	if len(seen) > 1 {
		return MixedInk, true
	}
	for ink := range seen {
		return ink, true
	}
	return "", false
}

// Glyph is the ink a native glyph paints in.
func (i *Inks) Glyph(glyph NativeGlyphInput) string {
	if glyph.HasColor {
		if strings.EqualFold(glyph.Color, "#000000") {
			return ""
		}
		return glyph.Color
	}
	if glyph.HasCell {
		if ink, known := i.cells[glyph.Cell]; known {
			return ink
		}
	}
	return i.table
}

// Rule is the ink a native table rule paints in.
func (i *Inks) Rule(color string, hasOwner, hasSlot bool) string {
	if strings.EqualFold(color, "#000000") {
		return ""
	}
	if color != "" {
		return color
	}
	if !hasOwner || !hasSlot {
		return i.table
	}
	return ""
}
