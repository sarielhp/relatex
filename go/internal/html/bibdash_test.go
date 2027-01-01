package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestBibDashRuleHasAccessibleEmDashesInHTML(t *testing.T) {
	entryID := int64(2)
	lbl, sp, rest := "[Bei87b]", " ", ", On the derived category"
	w, h, d := int64(1572864), int64(26214), int64(0)
	proseLbl := "Name: "
	doc := &paperdoc.Document{
		Root: "root",
		Citations: map[string]any{
			"status": "projected", "qualified": false,
			"entries": []any{
				map[string]any{"id": int64(1), "key": "A", "number": "Bei87a", "blocks": []any{"b1"}},
				map[string]any{"id": entryID, "key": "B", "number": "Bei87b", "blocks": []any{"b2"}},
			},
			"calls": []any{}, "links": []any{},
		},
		Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"b1", "b2", "p1"}},
			"b1":   {ID: "b1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("[Bei87a] Author."), BibliographyEntry: new(int64(1))}}},
			"b2": {ID: "b2", Type: "paragraph", Content: []*paperdoc.Span{
				{Type: "text", Text: &lbl, BibliographyEntry: &entryID},
				{Type: "text", Text: &sp},
				{Type: "rule", WidthSP: &w, HeightSP: &h, DepthSP: &d},
				{Type: "text", Text: &rest, BibliographyEntry: &entryID},
			}},
			"p1": {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{
				{Type: "text", Text: &proseLbl},
				{Type: "rule", WidthSP: &w, HeightSP: &h, DepthSP: &d},
			}},
		},
	}
	paper := &Paper{doc: doc}
	out := paper.RenderNode("root")
	wantBib := `<span data-kind="rule" role="img" aria-label="Same author as above" data-width-sp="1572864"`
	if !strings.Contains(out, wantBib) {
		t.Fatalf("bibliography rule missing accessible em dashes:\n%s", out)
	}
	// Prose form-field rule must not get bibliography dash aria-label.
	if strings.Count(out, `aria-label="Same author as above"`) != 1 {
		t.Fatalf("expected exactly one bib-dash aria-label, got:\n%s", out)
	}
}
