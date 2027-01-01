package typsttables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// A cell of two proof trees beside one another is one line, deeper than high by the room of \\[4ex]; beside words, or wider than the cell
// together, they are lines nobody counted (papers/0229).
func TestTreesBesideOneAnotherAreOneLine(t *testing.T) {
	tree := `<math xmlns="x"><mpadded depth="7pt" height="13pt" voffset="-7pt" width="40.5pt"><mpadded depth="0pt" height="20pt" width="40.5pt"><mi>A</mi></mpadded></mpadded></math>`
	plain := `<math><mi>A</mi></math>`
	id, other, blank, words := "n-1", "n-2", "  ", "or"
	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{id: {MathML: &tree}, other: {MathML: &plain}}}
	formula := func(node *string) *paperdoc.Span { return &paperdoc.Span{Type: "math", Node: node} }
	text := func(value *string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: value} }
	for name, trial := range map[string]struct {
		content []*paperdoc.Span
		width   float64
		want    bool
	}{
		"two trees":    {[]*paperdoc.Span{formula(&id), text(&blank), formula(&id)}, 90, true},
		"too narrow":   {[]*paperdoc.Span{formula(&id), formula(&id)}, 60, false},
		"with words":   {[]*paperdoc.Span{formula(&id), text(&words)}, 90, false},
		"with a sign":  {[]*paperdoc.Span{formula(&id), formula(&other)}, 90, false},
		"nothing else": {[]*paperdoc.Span{text(&blank)}, 90, false},
	} {
		cell := &paperdoc.Cell{Content: trial.content, Extra: map[string]any{"width_sp": trial.width * 65536, "height_sp": 13.0 * 65536, "depth_sp": 25.0 * 65536}}
		geometry := &tableGeometry{}
		geometry.keepStacks(&core.Ctx{Doc: core.DocFacts{Document: doc, Nodes: doc.Nodes}}, []*paperdoc.Cell{nil, cell})
		if got := geometry.stacks[cell]; got != trial.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
