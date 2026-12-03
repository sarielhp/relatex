package paperdoc

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

func pageTotalBuilder(existingReference bool) (*builder, string) {
	identity := Identity{InputSHA256: strings.Repeat("a", 64)}
	rootID := (&builder{identity: identity}).uid("main", int64(0))
	b := &builder{identity: identity, nodes: map[string]*Node{rootID: {Children: []string{}}}, order: []string{},
		reading: readingOf(map[string]any{"targets": []any{map[string]any{"kind": "document_page_total", "label": "TotPages", "number": "9",
			"count": int64(9), "anchor": "page.9", "pdf_sha256": strings.Repeat("b", 64)}}})}
	if existingReference {
		b.nodes["existing"] = NodeFromMap(map[string]any{"content": []any{map[string]any{"type": "reference", "text": "9", "label": "TotPages", "target": "existing"}}})
		b.order = append(b.order, "existing")
	}
	b.buildDocumentPageTotals()
	return b, rootID
}

func TestDocumentPageTotalRecordsFooterReferenceWhenNoUseWasRetained(t *testing.T) {
	b, rootID := pageTotalBuilder(false)
	id := b.uid("document_page_total", "TotPages")
	node := b.nodes[id]
	if len(node.Content) != 1 || !validPageTotalReference(node.Content[0], node, 9) {
		t.Fatalf("page-total content = %v", node.Content)
	}
	if !canonjson.Equal(b.nodes[rootID].Map()["children"], []any{id}) {
		t.Fatalf("root children = %v", b.nodes[rootID].Children)
	}
	doc := &Document{
		Root:     rootID,
		Nodes:    b.nodes,
		Labels:   map[string]*Label{"TotPages": {Target: id, Number: new("9")}},
		Metadata: pageMetadata(&id),
	}
	v := &validation{doc: doc, nodes: b.nodes}
	v.validatePageTotal(node)
}

func TestPageTotalOwnershipUsesMetadataOverrides(t *testing.T) {
	const id = "total"
	for _, tc := range []struct {
		name  string
		extra map[string]any
		want  bool
	}{
		{"override status and target", map[string]any{"status": "partial", "source_page_total": id}, true},
		{"wrong status", map[string]any{"status": "unavailable", "source_page_total": id}, false},
		{"wrong target", map[string]any{"status": "partial", "source_page_total": "other"}, false},
		{"unexpected key", map[string]any{"status": "partial", "source_page_total": id, "other": nil}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &Metadata{Status: new("unavailable"), Extra: tc.extra}
			if got := m.ownsPageTotal(id); got != tc.want {
				t.Fatalf("ownsPageTotal(%q) = %v for %#v, want %v", id, got, m.record(), tc.want)
			}
		})
	}
}

func TestDocumentPageTotalDoesNotDuplicateAReferenceAlreadyInTheReading(t *testing.T) {
	b, rootID := pageTotalBuilder(true)
	id := b.uid("document_page_total", "TotPages")
	node := b.nodes[id]
	if node.Content != nil {
		t.Fatalf("duplicate page-total reference content = %v", node.Content)
	}
	doc := &Document{
		Root:     rootID,
		Nodes:    b.nodes,
		Labels:   map[string]*Label{"TotPages": {Target: id, Number: new("9")}},
		Metadata: pageMetadata(&id),
	}
	v := &validation{doc: doc, nodes: b.nodes}
	v.validatePageTotal(node)
}
