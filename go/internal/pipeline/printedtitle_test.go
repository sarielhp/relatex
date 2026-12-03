package pipeline

import (
	"testing"
)

func titleLine(text string, size int64) map[string]any {
	return map[string]any{"type": "paragraph", "content": []any{map[string]any{"text": text, "style": map[string]any{"size_sp": size}}}}
}

// A smaller second title line is the page's notice, not the document's title (decision 196, item 16).
func TestPrintedTitleDropsASmallerNotice(t *testing.T) {
	const notice = "This book was published by the AMS. Please do not distribute."
	document := map[string]any{"main_block_order": []any{"a", "b", "h"}, "nodes": map[string]any{
		"a": titleLine(" Geometric Approximation Algorithms", 1359217), "b": titleLine(notice, 717619),
		"h": map[string]any{"type": "heading"}}}
	title := "Geometric Approximation Algorithms " + notice
	if got := printedTitle(document, title); got != "Geometric Approximation Algorithms" {
		t.Errorf("title = %q", got)
	}
	document["nodes"].(map[string]any)["b"] = titleLine(notice, 1359217)
	if got := printedTitle(document, title); got != title {
		t.Errorf("an equal-sized second line was cut: %q", got)
	}
	if got := printedTitle(map[string]any{}, "A title"); got != "A title" {
		t.Errorf("title = %q", got)
	}
}
