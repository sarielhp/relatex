package html

import (
	"strings"
	"testing"
)

// TestFramedRendersAsFramedContainer verifies framed container HTML rendering and CSS via the role registry.
func TestFramedRendersAsFramedContainer(t *testing.T) {
	nodes := map[string]any{
		"f": map[string]any{"id": "f", "type": "framed", "children": []any{"p"}},
		"p": map[string]any{"id": "p", "type": "paragraph", "children": []any{}, "content": []any{map[string]any{"type": "text", "text": "Inside"}}},
	}
	paper := testPaper(map[string]any{"main_block_order": []any{"p"}}, nodes)
	got := paper.RenderNode("f")
	want := `<div id="f" data-structure="framed" class="framed"><p id="p" data-block="paragraph" class="paragraph"><span data-kind="text">Inside</span></p></div>`
	if got != want {
		t.Fatalf("framed html = %s, want %s", got, want)
	}
	if !strings.Contains(pageStyle, ".framed { margin: 1.25rem 0;") {
		t.Error("framed style missing from pageStyle")
	}
}
