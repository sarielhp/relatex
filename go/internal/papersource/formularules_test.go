// suite: unit
package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestDropFormulaRules(t *testing.T) {
	rule := func(id string, owner, width, height int64) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: new(int64)}},
			Extra: map[string]any{"provenance": map[string]any{"flow": []any{[]any{owner, int64(1), int64(1)}}}}}
	}
	for name, test := range map[string]struct {
		rule   *paperdoc.Node
		mathml string
		gone   bool
	}{
		"the outer line of the array":         {rule("r", 16, 26214, 550500), `<math><mspace mathbackground="#000000"/></math>`, true},
		"a line of another item":              {rule("r", 17, 26214, 550500), `<math><mspace mathbackground="#000000"/></math>`, false},
		"a line across":                       {rule("r", 16, 550500, 26214), `<math><mspace mathbackground="#000000"/></math>`, false},
		"beside a formula that draws no line": {rule("r", 16, 26214, 550500), `<math><mi>a</mi></math>`, false},
	} {
		formula := "m"
		display := &paperdoc.Node{ID: "d", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: &formula}},
			Extra: map[string]any{"provenance": map[string]any{"flow": []any{[]any{int64(16), int64(2), int64(10)}}}}}
		document := &paperdoc.Document{Root: "root", MainBlockOrder: []string{"d", "r"}, BlockOrder: []string{"d", "r"}, Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"d", "r"}}, "d": display, "r": test.rule,
			"m": {ID: "m", Type: "math", MathML: &test.mathml}}}
		(&Source{}).dropFormulaRules(document)
		want := []string{"d", "r"}
		if test.gone {
			want = want[:1]
		}
		for _, got := range [][]string{document.Nodes["root"].Children, document.MainBlockOrder, document.BlockOrder} {
			if !slices.Equal(got, want) {
				t.Errorf("%s: %v, want %v", name, got, want)
			}
		}
	}
}
