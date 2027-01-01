package typsttables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// groupGrid is a column of one-row cells, cell n in row n-1, of which only `own` has a text: the glyphs given.
func groupGrid(own int64, glyphs []any) *paperdoc.Grid {
	cells := []*paperdoc.Cell{}
	for row := range int64(3) {
		column, one := int64(0), int64(1)
		cell := &paperdoc.Cell{Row: &row, Column: &column, Rowspan: &one, Colspan: &one,
			Extra: map[string]any{"source_cell": row + 1, "height_sp": float64(row+10) * pointSP, "depth_sp": 4 * pointSP}}
		if row+1 == own {
			text := "abc"
			cell.Content = []*paperdoc.Span{{Text: &text}}
		}
		cells = append(cells, cell)
	}
	return &paperdoc.Grid{Cells: cells, Extra: map[string]any{"native_fragments": []any{threeRows(glyphs)}}}
}

// A text the PDF has in the middle of its own row and the empty rows beside it (\multirow{-3}) gets a cell of these rows.
func TestARaisedTextGetsACellOfItsRows(t *testing.T) {
	turned := func(y float64) []any {
		glyphs := wordGlyphs(3, 5, y, "abc")
		for _, glyph := range glyphs {
			glyph.(map[string]any)["transform"] = []any{[]any{0.0, 1.0, -1.0, 0.0, 5 * pointSP, y * pointSP}}
		}
		return glyphs
	}
	rule := tableRule{axis: "horizontal", start: 0, end: 1, y: 2}
	for _, test := range []struct {
		name        string
		own         int64
		glyphs      []any
		change      func(grid *paperdoc.Grid)
		rules       []tableRule
		head        []int
		first, rows int64
	}{
		{name: "over two rows", own: 3, glyphs: wordGlyphs(3, 5, 30.5, "abc"), first: 1, rows: 2},
		{name: "over three rows", own: 3, glyphs: wordGlyphs(3, 5, 23.5, "abc"), first: 0, rows: 3},
		{name: "turned", own: 3, glyphs: turned(28.5), first: 0, rows: 3},
		{name: "down", own: 1, glyphs: wordGlyphs(1, 5, 23.5, "abc"), first: 0, rows: 3},
		{name: "in its own row", own: 3, glyphs: wordGlyphs(3, 5, 38, "abc"), first: 2, rows: 1},
		{name: "between the middles", own: 3, glyphs: wordGlyphs(3, 5, 27, "abc"), first: 2, rows: 1},
		{name: "at the edge of its row, on its baseline", own: 3, glyphs: append(wordGlyphs(3, 5, 23, "abc"), wordGlyphs(3, 5, 38, "d")...), first: 2, rows: 1},
		{name: "a sign without letters", own: 3, glyphs: wordGlyphs(3, 5, 23.5, "√"), first: 2, rows: 1},
		{name: "a written cell above", own: 3, glyphs: append(wordGlyphs(3, 5, 23.5, "abc"), wordGlyphs(2, 5, 24, "d")...), first: 2, rows: 1},
		{name: "a rule between", own: 3, glyphs: wordGlyphs(3, 5, 23.5, "abc"), rules: []tableRule{rule}, first: 2, rows: 1},
		{name: "a rule beside", own: 3, glyphs: wordGlyphs(3, 5, 23.5, "abc"), rules: []tableRule{{axis: "horizontal", start: 1, end: 2, y: 2}}, first: 0, rows: 3},
		{name: "partly in the head", own: 3, glyphs: wordGlyphs(3, 5, 23.5, "abc"), head: []int{0}, first: 2, rows: 1},
		{name: "another colour", own: 3, glyphs: wordGlyphs(3, 5, 23.5, "abc"), first: 2, rows: 1,
			change: func(grid *paperdoc.Grid) { grid.Cells[1].Extra["fill"] = "#ffff00" }},
	} {
		grid := groupGrid(test.own, test.glyphs)
		if test.change != nil {
			test.change(grid)
		}
		joined, cells := joinRaised(grid, grid.Cells, test.rules, test.head)
		if len(joined.Cells) != len(cells) || len(cells) != 4-int(test.rows) {
			t.Errorf("%s: %d cells", test.name, len(cells))
			continue
		}
		for _, cell := range cells {
			if len(cell.Content) > 0 && (*cell.Row != test.first || *cell.Rowspan != test.rows || cell.Extra["height_sp"] != float64(test.first+10)*pointSP) {
				t.Errorf("%s: row %d, %d rows, height %v", test.name, *cell.Row, *cell.Rowspan, cell.Extra["height_sp"])
			}
		}
		if *grid.Cells[2].Rowspan != 1 || len(grid.Cells) != 3 {
			t.Errorf("%s: the grid itself is changed", test.name)
		}
	}
}
