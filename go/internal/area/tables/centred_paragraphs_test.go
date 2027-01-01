// suite: unit
package tables

import "testing"

// A p column has the alignment its printed lines show: in the middle after \centering, at the right after \raggedleft. A column whose lines
// begin at one edge, one line alone and two lines of one width keep the left one; three in the middle are centred (papers5/1187).
func TestParagraphColumnHasItsPrintedAlignment(t *testing.T) {
	const pt = 65536.0
	for name, test := range map[string]struct {
		cells [][][2]float64
		last  bool
		want  string
	}{
		"centred":               {[][][2]float64{{{30, 40}}, {{20, 60}}}, false, "c"},
		"centred lines":         {[][][2]float64{{{6, 88}, {40, 20}, {30, 40}}}, false, "c"},
		"at the right":          {[][][2]float64{{{54, 40}}, {{34, 60}}}, false, "r"},
		"at the left":           {[][][2]float64{{{6, 40}}, {{6, 60}}}, false, "l"},
		"one centred line":      {[][][2]float64{{{30, 40}}, {{6, 88}}}, false, "l"},
		"one off the middle":    {[][][2]float64{{{30, 40}}, {{20, 60}}, {{6, 50}}}, false, "l"},
		"lines of one width":    {[][][2]float64{{{30, 40}}, {{30, 40}}}, false, "l"},
		"ticks in the middle":   {[][][2]float64{{{45, 10}}, {{45, 10}}, {{45, 10}}, {{-5, 110}}}, false, "c"},
		"ticks at the left":     {[][][2]float64{{{6, 10}}, {{6, 10}}, {{6, 10}}}, false, "l"},
		"marks at the right":    {[][][2]float64{{{84, 10}}, {{84, 10}}}, false, "r"},
		"one mark at the right": {[][][2]float64{{{84, 10}}}, false, "l"},
		"wide lines of a width": {[][][2]float64{{{14, 80}}, {{14, 80}}}, false, "l"},
		"behind a double rule":  {[][][2]float64{{{31.2, 40}}, {{21.2, 60}}}, false, "c"},
		"nearly in the middle":  {[][][2]float64{{{30, 40}}, {{20.7, 60}}}, false, "c"},
		"no space at the right": {[][][2]float64{{{33, 40}}, {{23, 60}}}, true, "c"},
	} {
		e, row := &rich{cells: map[string]*CellDecl{}}, &NativeRow{OriginSP: []any{0.0, 0.0}}
		var glyphs []NativeGlyph
		var cells []*GridCell
		for index, lines := range test.cells {
			id := int64(index + 1)
			e.cells[key(id)] = &CellDecl{ID: id, Kind: "p", HasKind: true}
			row.Cells = append(row.Cells, &NativeRowCell{Cell: id, Left: 0.0, HasLeft: true, Width: 100 * pt, HasWidth: true})
			for at, line := range lines {
				glyphs = append(glyphs, NativeGlyph{Cell: id, SizeSP: 10 * pt, BaselineSP: []any{line[0] * pt, float64(at) * 12 * pt}, WidthSP: line[1] * pt, HasWidth: true})
			}
			cells = append(cells, &GridCell{Column: 1, Colspan: 1, Rowspan: 1, Alignment: "l", SourceCell: id, HasSourceCell: true, Wrap: true, PaddingSP: int64(6 * pt)})
		}
		if !test.last {
			cells = append(cells, &GridCell{Column: 2, Colspan: 1, Rowspan: 1, Alignment: "c"})
		}
		e.events = append(e.events, RichEvent{Type: "glyphs", Table: int64(7), Glyphs: glyphs})
		e.markCentredParagraphs(int64(7), []*NativeRow{row}, cells)
		for _, cell := range cells[:len(test.cells)] {
			if cell.Alignment != test.want {
				t.Errorf("%s: %s, want %s", name, cell.Alignment, test.want)
			}
		}
	}
}
