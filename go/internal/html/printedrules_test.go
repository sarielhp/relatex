package html

import (
	"strings"
	"testing"
)

func TestRuleAfterRendersPresentationHR(t *testing.T) {
	text := []any{map[string]any{"type": "text", "text": "Paragraph"}}
	nodes := map[string]any{
		"r": map[string]any{"id": "r", "type": "document", "children": []any{"c", "l", "n"}},
		"c": map[string]any{
			"id": "c", "type": "paragraph", "content": text,
			"rule_after": map[string]any{"width": 0.25, "thickness_pt": 0.4, "align": "center"},
		},
		"l": map[string]any{
			"id": "l", "type": "heading", "content": text,
			"rule_after": map[string]any{"width": 1.0, "thickness_pt": 1.5, "align": "left"},
		},
		"n": map[string]any{"id": "n", "type": "paragraph", "content": text},
	}
	paper := testPaper(map[string]any{"root": "r", "main_block_order": []any{"c", "l", "n"}}, nodes)

	gotC := paper.RenderNode("c")
	wantC := `<hr role="presentation" class="printed-rule" style="width:25%;border-top-width:1px;margin-left:auto;margin-right:auto"/>`
	if !strings.HasSuffix(gotC, wantC) {
		t.Errorf("centred rule_after = %q, want suffix %q", gotC, wantC)
	}

	gotL := paper.RenderNode("l")
	wantL := `<hr role="presentation" class="printed-rule" style="width:100%;border-top-width:2px;margin-left:0;margin-right:auto"/>`
	if !strings.HasSuffix(gotL, wantL) {
		t.Errorf("left rule_after = %q, want suffix %q", gotL, wantL)
	}

	if strings.Contains(paper.RenderNode("n"), "<hr") {
		t.Errorf("unexpected <hr> on node without rule_after: %q", paper.RenderNode("n"))
	}
	if !strings.Contains(paper.stylesheet(), "hr.printed-rule") {
		t.Errorf("stylesheet missing hr.printed-rule")
	}

	plain := testPaper(map[string]any{"main_block_order": []any{"n"}}, map[string]any{
		"n": map[string]any{"id": "n", "type": "paragraph", "content": text},
	})
	if strings.Contains(plain.stylesheet(), "hr.printed-rule") {
		t.Errorf("stylesheet emitted hr.printed-rule when no node has rule_after")
	}
}
