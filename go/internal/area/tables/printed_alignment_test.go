package tables

import "testing"

// printedAlignmentFixture is a table 7 of one {c} column whose cells TeX set with the given inks (left edge, width) in a
// box 100 pt wide at the origin; each cell has a glyph run of that ink.
func printedAlignmentFixture(inks [][2]float64) (*rich, []*NativeRow, []*GridCell) {
	const pt = 65536.0
	e := &rich{cells: map[string]*CellDecl{}}
	rows := []*NativeRow{}
	cells := []*GridCell{}
	glyphs := []NativeGlyph{}
	for index, ink := range inks {
		id := int64(index + 1)
		e.cells[key(id)] = &CellDecl{ID: id, Kind: "c", HasKind: true}
		rows = append(rows, &NativeRow{OriginSP: []any{0.0, 0.0}, Cells: []*NativeRowCell{{Cell: id, Left: 0.0, HasLeft: true, Width: 100 * pt, HasWidth: true}}})
		glyphs = append(glyphs, NativeGlyph{Cell: id, Text: "x", BaselineSP: []any{ink[0] * pt, 0.0}, WidthSP: ink[1] * pt, HasWidth: true})
		cells = append(cells, &GridCell{Column: 0, Colspan: 1, Rowspan: 1, Alignment: "c", SourceCell: id, HasSourceCell: true})
	}
	e.events = append(e.events, RichEvent{Type: "glyphs", Table: int64(7), Glyphs: glyphs})
	return e, rows, cells
}

// A {c} column whose cells TeX set flush left (a \raggedright parbox) is exported l; a column of centred cells keeps c,
// and one cell alone proves nothing.
func TestCellsPrintedFlushLeftInACenteredColumnAreLeftAligned(t *testing.T) {
	e, rows, cells := printedAlignmentFixture([][2]float64{{5, 90}, {5, 40}, {5, 60}})
	e.markPrintedAlignments(int64(7), rows, cells)
	for _, cell := range cells[1:] {
		if cell.Alignment != "l" {
			t.Fatalf("flush-left cell exported %v", cell.Alignment)
		}
	}
	e, rows, cells = printedAlignmentFixture([][2]float64{{30, 40}, {20, 60}, {10, 80}})
	e.markPrintedAlignments(int64(7), rows, cells)
	for _, cell := range cells {
		if cell.Alignment != "c" {
			t.Fatalf("centred cell exported %v", cell.Alignment)
		}
	}
	e, rows, cells = printedAlignmentFixture([][2]float64{{5, 40}})
	e.markPrintedAlignments(int64(7), rows, cells)
	if cells[0].Alignment != "c" {
		t.Fatalf("a single cell's reading was taken: %v", cells[0].Alignment)
	}
}
