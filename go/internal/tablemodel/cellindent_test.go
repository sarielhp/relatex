package tablemodel

import "testing"

// The space an author set beside the text of a cell (\quad, \hspace, a phantom) stands beside it on the page: the cell is 40 pt wide
// with 6 pt of \tabcolsep (papers/0057, "\quad $+$ TSVAD").
func TestSpaceSetBesideTheTextOfACellIsKept(t *testing.T) {
	for _, test := range []struct {
		name             string
		alignment        string
		wrap             bool
		start, end       int64
		left, right, one int64
	}{
		{"text at the edge", "l", false, 6, 20, 0, 0, 0},
		{"\\quad before the text", "l", false, 16, 30, 10, 0, 0},
		{"\\quad after the text of an r column", "r", false, 10, 24, 0, 10, 0},
		{"a short number of an r column", "r", false, 24, 34, 0, 0, 0},
		{"a centred word", "c", false, 15, 25, 0, 0, 0},
		{"a phantom before a centred number", "c", false, 18, 32, 10, 0, 0},
		{"a phantom after a centred number", "c", false, 10, 26, 0, 4, 0},
		{"a paragraph of one indented line", "l", true, 9, 24, 0, 0, 3},
		{"a centred line of a paragraph column", "l", true, 15, 25, 0, 0, 0},
		{"a line of a paragraph column at the right", "l", true, 20, 34, 0, 0, 0},
		{"an indented line too long for its cell", "l", true, 9, 37, 0, 0, 3},
		{"text that stands out", "l", false, -9, 40, 0, 0, 0},
	} {
		cell := map[string]any{"alignment": test.alignment, "content": []any{map[string]any{"type": "text"}}}
		records := &TableRecords{Grid: roomGrid(cell, test.start, test.end)}
		cell["wrap"] = test.wrap
		want := CellIndent{float64(test.left * pt), float64(test.right * pt), float64(test.one * pt)}
		if got := records.Indent(cell); got != want {
			t.Errorf("%s: %v, want %v", test.name, got, want)
		}
	}
	picture := map[string]any{"alignment": "l", "content": []any{map[string]any{"type": "image"}, map[string]any{"type": "text"}}}
	records := &TableRecords{Grid: roomGrid(picture, 20, 30)}
	if got := records.Indent(picture); got != (CellIndent{}) {
		t.Errorf("text after a picture is indented: %v", got)
	}
}

// Of a paragraph with several lines only the first is indented, and only where the others begin at one edge.
func TestFirstLineOfAParagraphCellIsIndented(t *testing.T) {
	for name, test := range map[string]struct {
		starts []int64
		want   int64
	}{
		"indented first line": {[]int64{10, 6, 6}, 4}, "even lines": {[]int64{6, 6}, 0}, "centred lines": {[]int64{10, 6, 12}, 0},
		"a hanging paragraph": {[]int64{6, 12, 12}, 0},
	} {
		cell := map[string]any{"alignment": "l", "content": []any{map[string]any{"type": "text"}}}
		records := &TableRecords{Grid: roomGrid(cell, 6, 34)}
		cell["wrap"] = true
		glyphs := []any{}
		for line, start := range test.starts {
			glyphs = append(glyphs, map[string]any{"cell": int64(7), "size_sp": 10 * pt, "baseline_sp": []any{(100 + start) * pt, int64(12*line) * pt},
				"width_sp": (34 - start) * pt})
		}
		records.Grid["native_fragments"].([]any)[0].(map[string]any)["glyphs"] = glyphs
		if got := records.Indent(cell); got != (CellIndent{First: float64(test.want * pt)}) {
			t.Errorf("%s: %v, want %v pt", name, got, test.want)
		}
	}
}
