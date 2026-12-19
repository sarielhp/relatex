package mathexport

import (
	"strings"
	"testing"
)

func TestLinkOnlyTheMarkedTextOfOneMathBox(t *testing.T) {
	page := `<math><mrow><mn>3</mn><mtext>Using Inequality 3.</mtext></mrow></math>`
	span := map[string]any{"text": "3", "mtext": "Using Inequality 3.", "target": "cell"}
	root := ParseRaw(page)
	links := CellReferences(root, []any{span})
	want := CellReference{Box: "Using Inequality 3.", Text: "3", Target: "cell"}
	if len(links) != 1 || links[0] != want || root.String() != page {
		t.Fatalf("wrong reference or altered formula: %+v, %s", links, root.String())
	}
	for _, other := range []string{`<math><mtext>Using Inequality 13.</mtext></math>`, strings.Replace(page, "</mrow>", "<mtext>Using Inequality 3.</mtext></mrow>", 1)} {
		if len(CellReferences(ParseRaw(other), []any{span})) != 0 {
			t.Error("linked ambiguous or different text", other)
		}
	}
	span["mtext"] = "3 and 3"
	if len(CellReferences(ParseRaw("<math><mtext>3 and 3</mtext></math>"), []any{span})) != 0 {
		t.Error("linked a repeated number in a single box")
	}
}
