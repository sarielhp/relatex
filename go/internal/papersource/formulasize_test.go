// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestFormulasBetweenSizes(t *testing.T) {
	word := func(size int64) *paperdoc.Span {
		text := "82.61"
		return &paperdoc.Span{Type: "text", Text: &text, Style: &paperdoc.Style{SizeSP: &size}}
	}
	id, sign := "m", "<math><mo>±</mo></math>"
	formula := &paperdoc.Span{Type: "math", Node: &id}
	for name, test := range map[string]struct {
		list   []*paperdoc.Span
		mathml string
		want   int64
	}{
		"smaller after":     {[]*paperdoc.Span{word(100), formula, word(50)}, sign, 50},
		"smaller before":    {[]*paperdoc.Span{word(50), formula, word(100)}, sign, 50},
		"one size":          {[]*paperdoc.Span{word(100), formula, word(100)}, sign, 0},
		"words on one side": {[]*paperdoc.Span{formula, word(50)}, sign, 0},
	} {
		node := &paperdoc.Node{ID: id, Type: "math", MathML: &test.mathml}
		found := map[*paperdoc.Node]int64{}
		formulasBetweenSizes(&paperdoc.Document{Nodes: map[string]*paperdoc.Node{id: node}}, test.list, found)
		if found[node] != test.want {
			t.Errorf("%s: %d, want %d", name, found[node], test.want)
		}
	}
}
