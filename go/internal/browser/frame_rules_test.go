package browser

import "testing"

// A rule frame's rules (svjour3's head box, html/ruleframe.go) stay in the page, hidden, so the
// paper's blocks still hold them: a page that drops them is a changed paper (regression: paper
// 0015 failed the export when the frame removed the rule spans).
func TestBlocksKeepRulesOfAFrame(t *testing.T) {
	rule := map[string]any{"type": "rule", "width_sp": int64(34105205), "height_sp": int64(26214), "depth_sp": int64(0)}
	blocks := []projectedNode{readNode(map[string]any{"id": "n-0", "type": "paragraph", "content": []any{rule}}, "content")}
	page := func(content ...any) map[string]any {
		return map[string]any{"blocks": []any{map[string]any{"id": "n-0", "type": "paragraph", "content": content}},
			"structures": []any{}, "math": []any{}}
	}
	verifyBlocksAndMath("../../..", readDOM(page(rule)), nil, blocks, nil, map[string]any{}, nil, 0, nil, nil, nil)
	if message := failure(func() {
		verifyBlocksAndMath("../../..", readDOM(page()), nil, blocks, nil, map[string]any{}, nil, 0, nil, nil, nil)
	}); message != "Browser changed paper blocks" {
		t.Errorf("a page without the frame's rule: %q", message)
	}
}
