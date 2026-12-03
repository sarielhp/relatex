package html

import (
	"strings"
	"testing"
)

// A paragraph's recorded alignment is an attribute the page's style sets; the default has none.
func TestParagraphAlignIsAnAttribute(t *testing.T) {
	text := []any{map[string]any{"type": "text", "text": "Authors"}}
	nodes := map[string]any{
		"c": map[string]any{"id": "c", "type": "paragraph", "content": text, "align": "center"},
		"r": map[string]any{"id": "r", "type": "paragraph", "content": text, "align": "right"},
		"l": map[string]any{"id": "l", "type": "paragraph", "content": text},
	}
	paper := testPaper(map[string]any{"main_block_order": []any{"c", "r", "l"}}, nodes)
	for id, want := range map[string]string{"c": ` data-align="center"`, "r": ` data-align="right"`, "l": ""} {
		if got := strings.Contains(paper.RenderNode(id), "data-align"); got != (want != "") {
			t.Errorf("%s: %s", id, paper.RenderNode(id))
		}
		if want != "" && !strings.Contains(paper.RenderNode(id), want) {
			t.Errorf("%s lacks %s", id, want)
		}
	}
}

// A block holding a table is a div; it carries the alignment too (papers5/1403, papers2/0512 authors).
func TestTableBlockCarriesAlign(t *testing.T) {
	content := []any{map[string]any{"type": "table_grid", "id": "t1", "grid": map[string]any{}}}
	node := map[string]any{"id": "b", "type": "paragraph", "content": content, "align": "center"}
	if got := alignAttribute(testNode(node)); got != ` data-align="center"` || alignAttribute(testNode(map[string]any{})) != "" {
		t.Errorf("attribute %q", got)
	}
}
