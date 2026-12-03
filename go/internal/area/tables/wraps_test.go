package tables

import "testing"

// glyphEvent is a rich_table glyphs event: one glyph of the given cell per baseline.
func glyphEvent(cell, size int64, baselines ...int64) RichEvent {
	glyphs := []NativeGlyph{}
	for _, y := range baselines {
		glyphs = append(glyphs, NativeGlyph{Cell: cell, SizeSP: size, BaselineSP: []any{int64(0), y}})
	}
	return RichEvent{Type: "glyphs", Table: int64(1), Glyphs: glyphs}
}

// A minipage cell whose text TeX broke over lines wraps in the browser (good_pairs Figure 1.3,
// max_level Figure 1.1); a one-line cell keeps its width-exact nowrap, and a script's shifted baseline
// is not a second line.
func TestWrapsInTeXReadsLinesFromGlyphBaselines(t *testing.T) {
	declaration := &CellDecl{Table: int64(1), ID: int64(7)}
	size := int64(717619)
	cases := map[string]struct {
		events []RichEvent
		want   bool
	}{
		"two lines":  {[]RichEvent{glyphEvent(7, size, 1000000, 1000000, 1900000)}, true},
		"one line":   {[]RichEvent{glyphEvent(7, size, 1000000, 1000000)}, false},
		"script":     {[]RichEvent{glyphEvent(7, size, 1000000, 1200000), glyphEvent(7, size/2, 1000000)}, false},
		"other cell": {[]RichEvent{glyphEvent(8, size, 1000000, 1900000)}, false},
		"no glyphs":  {nil, false},
	}
	for name, c := range cases {
		e := &rich{events: c.events}
		if got := e.wrapsInTeX(declaration); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
