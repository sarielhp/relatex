// suite: unit
package tables

import "testing"

// A caption TeX broke into lines in a \multicolumn{3}{c} wider than the table begins every line at one edge; centred lines do not, and
// a paragraph in one column is placed by the letter of the column.
func TestParagraphOfASpanningCellIsFlushLeft(t *testing.T) {
	const pt = 65536.0
	for name, test := range map[string]struct {
		lines   [][2]float64
		colspan int64
		want    string
	}{
		"wider than the table": {[][2]float64{{-50, 200}, {-50, 200}, {-50, 40}}, 3, "l"},
		"as wide as the table": {[][2]float64{{6, 88}, {6, 40}}, 3, "l"},
		"centred lines":        {[][2]float64{{-50, 200}, {20, 60}}, 3, "c"},
		"one line":             {[][2]float64{{-50, 200}}, 3, "c"},
		"narrower than that":   {[][2]float64{{30, 40}, {30, 20}}, 3, "l"},
		"off the middle":       {[][2]float64{{30, 40}, {30, 38}, {30, 20}}, 1, "c"},
		"a cell of one column": {[][2]float64{{6, 88}, {6, 40}}, 1, "c"},
	} {
		e := &rich{cells: map[string]*CellDecl{}}
		e.cells[key(int64(1))] = &CellDecl{ID: int64(1), Kind: "c", HasKind: true}
		rows := []*NativeRow{{OriginSP: []any{0.0, 0.0}, Cells: []*NativeRowCell{{Cell: int64(1), Left: 0.0, HasLeft: true, Width: 100 * pt, HasWidth: true}}}}
		var glyphs []NativeGlyph
		for index, line := range test.lines {
			glyphs = append(glyphs, NativeGlyph{Cell: int64(1), SizeSP: 10 * pt, BaselineSP: []any{line[0] * pt, float64(index) * 12 * pt}, WidthSP: line[1] * pt, HasWidth: true})
		}
		e.events = append(e.events, RichEvent{Type: "glyphs", Table: int64(7), Glyphs: glyphs})
		cells := []*GridCell{{Colspan: test.colspan, Rowspan: 1, Alignment: "c", SourceCell: int64(1), HasSourceCell: true, Wrap: true, PaddingSP: int64(6 * pt)}}
		e.markFlushParagraphs(int64(7), rows, cells)
		if cells[0].Alignment != test.want {
			t.Errorf("%s: %s, want %s", name, cells[0].Alignment, test.want)
		}
	}
}
