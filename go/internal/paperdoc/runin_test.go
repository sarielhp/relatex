package paperdoc

import (
	"testing"
)

// A run-in heading's paragraph carries its title's span count in its own copy of the semantics;
// another block, or a count beyond the content, carries none.
func TestRuninTitleSpans(t *testing.T) {
	semantics := map[string]any{"kind": "heading", "runin": true, "level": int64(4)}
	shared := SemanticsFromMap(semantics)
	fields := withTitle(shared, blockOf(map[string]any{"type": "paragraph", "title_spans": int64(2)}), 3)
	if got := fields.Map()["title_spans"]; got != int64(2) || shared.TitleSpans != nil || semantics["title_spans"] != nil {
		t.Errorf("title spans %v, shared semantics %v", got, semantics)
	}
	for _, block := range []map[string]any{{"type": "paragraph", "title_spans": int64(4)}, {"type": "paragraph"}} {
		if _, has := withTitle(shared, blockOf(block), 3).Map()["title_spans"]; has {
			t.Errorf("no title for %v", block)
		}
	}
	displayed := SemanticsFromMap(map[string]any{"kind": "heading", "runin": false})
	if _, has := withTitle(displayed, blockOf(map[string]any{"type": "paragraph", "title_spans": int64(1)}), 2).Map()["title_spans"]; has {
		t.Error("a displayed heading has no run-in title")
	}
}
