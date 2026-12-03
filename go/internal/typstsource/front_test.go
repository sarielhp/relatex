package typstsource

import (
	"strings"
	"testing"
)

func TestTitleWithInlineMathPrecedesAuthors(t *testing.T) {
	title := map[string]any{"id": "title", "type": "paragraph", "content": []any{
		text("Production of "), map[string]any{"type": "math", "node": "z"},
	}}
	formula := map[string]any{"id": "z", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>𝑍</mi><mi>𝑐</mi></msub><mo>(</mo><mn>3900</mn><mo>)</mo></math>`}
	document := testDocument(nil, []map[string]any{title, formula, paragraphOf("author", "A. Author")}, nil)
	nodes := document["nodes"].(map[string]any)
	nodes["root"].(map[string]any)["children"] = []any{"title", "author"}
	document["frontmatter"] = map[string]any{"title": "Production of Z_c(3900)", "authors": []any{map[string]any{"name": "A. Author"}}}

	output, _ := renderTest(t, document)
	const titleText = "Production of $Z_c ( 3900 )$"
	const formatted = "#align(center, text(size: 17pt, strong[" + titleText + "]))"
	beforeAuthors, authors, found := strings.Cut(output, "#align(center, grid(")
	if !found || !strings.Contains(authors, "[A. Author]") || !strings.Contains(beforeAuthors, formatted) || strings.Count(output, "Production of ") != 1 {
		t.Errorf("want the formatted math title once, before the author grid, got:\n%s", output)
	}
}
