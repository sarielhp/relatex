package typsttables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The label of a \rdelim (slides/0018), a formula LaTeX printed past the edge of its table, does not stretch a table of
// l columns over the text. Words in such a cell, a table that keeps its width or a paragraph column still do.
func TestALabelPastTheEdgeDoesNotWrapItsTable(t *testing.T) {
	for _, test := range []struct {
		name, preamble, kind string
		glyph                int64
		want                 bool
	}{
		{"formula past the edge", "lll", "math", 60, false},
		{"formula inside", "lll", "math", 10, true},
		{"words past the edge", "lll", "text", 60, true},
		{"formula in a paragraph column", "lp{3cm}", "math", 60, true},
	} {
		glyphs := []any{
			map[string]any{"baseline_sp": []any{int64(-20), int64(0)}, "width_sp": int64(5)},
			map[string]any{"baseline_sp": []any{int64(70), int64(0)}, "width_sp": test.glyph},
		}
		grid := &paperdoc.Grid{Extra: map[string]any{"native_preamble": test.preamble, "width_sp": int64(100),
			"native_fragments": []any{map[string]any{"glyphs": glyphs}}}}
		cell := &paperdoc.Cell{Extra: map[string]any{"wrap": true}, Content: []*paperdoc.Span{{Type: test.kind}}}
		if got := tableWraps(grid, []*paperdoc.Cell{cell}); got != test.want {
			t.Errorf("%s: wraps = %v, want %v", test.name, got, test.want)
		}
	}
}
