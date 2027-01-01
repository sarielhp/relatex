package typsttables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A cell with only an image, a drawn rule, a formula, a nested table or a note call shows something; blank text and
// a rule that draws nothing (a strut, a colour fill) leave it empty, so its row keeps only the recorded height. A row
// of such cells is not dropped as a spacer.
func TestCellHasContent(t *testing.T) {
	size := func(value int64) *int64 { return &value }
	rule := func(width int64) *paperdoc.Span {
		return &paperdoc.Span{Type: "rule", WidthSP: size(width), HeightSP: size(65536), DepthSP: size(0)}
	}
	for _, c := range []struct {
		name string
		span *paperdoc.Span
		want bool
	}{
		{"image", &paperdoc.Span{Type: "image", Asset: new("a")}, true},
		{"drawn rule", rule(655360), true},
		{"strut", rule(0), false},
		{"formula", &paperdoc.Span{Type: "math", Node: new("m")}, true},
		{"nested table", &paperdoc.Span{Type: "table_grid", Grid: &paperdoc.Grid{}}, true},
		{"note call", &paperdoc.Span{Type: "note_reference", Target: new("n")}, true},
		{"text", &paperdoc.Span{Type: "text", Text: new("x")}, true},
		{"line break", &paperdoc.Span{Type: "text", LineBreak: true}, true},
		{"blank text", &paperdoc.Span{Type: "text", Text: new("  ")}, false},
		{"blank symbol", &paperdoc.Span{Type: "symbol", Text: new("")}, false},
		{"symbol image", &paperdoc.Span{Type: "symbol", Image: &paperdoc.Span{Type: "image"}}, true},
	} {
		cell := &paperdoc.Cell{Content: []*paperdoc.Span{c.span}, Row: size(0), Rowspan: size(1)}
		if got := cellHasContent(cell); got != c.want {
			t.Errorf("%s: cellHasContent = %v, want %v", c.name, got, c.want)
		}
		if got := emptySpacerRow(0, []*paperdoc.Cell{cell}); got == c.want {
			t.Errorf("%s: emptySpacerRow = %v, want %v", c.name, got, !c.want)
		}
	}
}
