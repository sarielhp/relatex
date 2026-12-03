package mathexport

import (
	"strings"
	"testing"
)

func TestLinkOnlyTheMarkedTextOfOneMathBox(t *testing.T) {
	page := `<math><mrow><mn>3</mn><mtext>Using Inequality 3.</mtext></mrow></math>`
	span := map[string]any{"text": "3", "mtext": "Using Inequality 3.", "target": "cell"}
	linked := linkCellReferences(page, []any{span})
	if !strings.Contains(linked, `<mtext>Using Inequality <a href='#cell' xmlns='http://www.w3.org/1999/xhtml'>3</a>.</mtext>`) {
		t.Fatal(linked)
	}
	for _, other := range []string{`<math><mtext>Using Inequality 13.</mtext></math>`, strings.Replace(page, "</mrow>", "<mtext>Using Inequality 3.</mtext></mrow>", 1)} {
		if strings.Contains(linkCellReferences(other, []any{span}), "href=") {
			t.Error("linked ambiguous or different text", other)
		}
	}
}
