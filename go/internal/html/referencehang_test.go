package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestReferenceHangCSS(t *testing.T) {
	hang, wide := int64(1090), int64(3200)
	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"e2": {ID: "e2", Type: "paragraph", HangMilliEm: &hang},
		"e1": {ID: "e1", Type: "paragraph", HangMilliEm: &hang},
		"e3": {ID: "e3", Type: "paragraph", HangMilliEm: &wide},
		"p1": {ID: "p1", Type: "paragraph"},
		"h1": {ID: "h1", Type: "heading", HangMilliEm: &hang},
	}}
	got := referenceHangCSS(doc)
	want := "#e1,#e2{padding-inline-start:1.09em;text-indent:-1.09em}\n" +
		"#e3{padding-inline-start:2.5em;text-indent:-2.5em}\n"
	if got != want {
		t.Fatalf("referenceHangCSS =\n%q\nwant:\n%q", got, want)
	}
	if empty := referenceHangCSS(&paperdoc.Document{}); empty != "" {
		t.Fatalf("expected empty CSS, got %q", empty)
	}
}

func TestRenderIncludesReferenceHangCSS(t *testing.T) {
	paper := testPaper(map[string]any{
		"root":      "root",
		"citations": map[string]any{"status": "none", "entries": map[string]any{}, "links": map[string]any{}},
	}, map[string]any{
		"root": map[string]any{"id": "root", "type": "document", "children": []any{"e1", "e2"}},
		"e1": map[string]any{
			"id": "e1", "type": "paragraph", "hang_milli_em": int64(1500),
			"content": []any{map[string]any{"type": "text", "text": "Author A. 2018. Long title.", "bibliography_entry": int64(1)}},
		},
		"e2": map[string]any{
			"id": "e2", "type": "paragraph", "hang_milli_em": int64(1500),
			"content": []any{map[string]any{"type": "text", "text": "Author B. 2019. Short.", "bibliography_entry": int64(2)}},
		},
	})
	page := paper.Render()
	want := "#e1,#e2{padding-inline-start:1.5em;text-indent:-1.5em}"
	if !strings.Contains(page, want) {
		t.Fatalf("rendered page missing %q", want)
	}
}
