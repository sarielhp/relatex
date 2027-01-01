package typsttables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// threeRows is a fragment of three rows, each 10 points high and 4 deep, with the given glyphs.
func threeRows(glyphs []any) map[string]any {
	rows := []any{}
	for row := range 3 {
		rows = append(rows, map[string]any{"row": int64(row), "origin_sp": []any{0.0, float64(14*row) * pointSP}, "height": 10 * pointSP, "depth": 4 * pointSP})
	}
	return map[string]any{"rows": rows, "glyphs": glyphs}
}

// The text of a cell of several rows stands where LaTeX has it: \multirow in the middle, tabularray also at the first or last row.
func TestThePlaceOfACellOfSeveralRows(t *testing.T) {
	turn := func(angle, y float64) []any { // "abc" from the point (5, y) on, turned about it
		glyphs := wordGlyphs(1, 5, y, "abc")
		for _, glyph := range glyphs {
			glyph.(map[string]any)["transform"] = []any{[]any{0.0, angle, -angle, 0.0, 5 * pointSP, y * pointSP}}
		}
		return glyphs
	}
	for _, test := range []struct {
		name     string
		glyphs   []any
		rows     int64
		turn     int
		fragment bool
		want     string
	}{
		{"the first row", wordGlyphs(1, 5, 10, "abc"), 3, 0, true, "top"},
		{"the middle", wordGlyphs(1, 5, 23.5, "abc"), 3, 0, true, "horizon"},
		{"the last row", wordGlyphs(1, 5, 38, "abc"), 3, 0, true, "bottom"},
		{"two lines in the middle", append(wordGlyphs(1, 5, 18, "abc"), wordGlyphs(1, 5, 29, "def")...), 3, 0, true, "horizon"},
		{"lines that fill the rows", append(wordGlyphs(1, 5, 10, "abc"), wordGlyphs(1, 5, 38, "def")...), 3, 0, true, "horizon"},
		{"one row", wordGlyphs(1, 5, 8, "abc"), 1, 0, true, ""},
		{"no glyphs", nil, 3, 0, true, ""},
		{"turned upwards in the middle", turn(1, 28.5), 3, 90, true, "horizon"},
		{"turned downwards in the middle", turn(-1, 13.5), 3, -90, true, "horizon"},
		{"turned from the foot", turn(1, 38), 3, 90, true, "bottom"},
		{"turned at the top", turn(1, 15), 3, 90, true, "top"},
		{"turned in one row", turn(1, 10), 1, 90, true, "bottom"},
		{"no record", nil, 3, 0, false, ""},
	} {
		row := int64(0)
		cell := &paperdoc.Cell{Row: &row, Rowspan: &test.rows, Extra: map[string]any{"source_cell": int64(1)}}
		grid := &paperdoc.Grid{Cells: []*paperdoc.Cell{cell}, Extra: map[string]any{}}
		if test.fragment {
			grid.Extra["native_fragments"] = []any{threeRows(test.glyphs)}
		}
		if got := recordedPlaces(grid, map[int64]int{1: test.turn})[1]; got != test.want {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}

// The place goes with the cell's alignment across.
func TestACellOfSeveralRowsIsAlignedDownThem(t *testing.T) {
	column, rows, left := int64(0), int64(3), "left"
	cell := &paperdoc.Cell{Column: &column, Rowspan: &rows, Alignment: &left, Extra: map[string]any{"source_cell": int64(1)}}
	for place, want := range map[string]string{"horizon": "left + horizon", "bottom": "left + bottom", "top": "", "": ""} {
		geometry := &tableGeometry{aligns: []string{"left"}, places: map[int64]string{1: place}}
		if got := geometry.alignArg(cell); got != want {
			t.Errorf("%q: %q, want %q", place, got, want)
		}
	}
	turned := &tableGeometry{aligns: []string{"left"}, turns: map[int64]int{1: 90}}
	if got := turned.alignArg(cell); got != "left + horizon" {
		t.Errorf("a turned text without a place: %q", got)
	}
}
