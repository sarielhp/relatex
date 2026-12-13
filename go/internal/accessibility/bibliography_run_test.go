package accessibility

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// runLandmarkDocument is a document whose bibliography entries follow a paragraph in their
// section: no section landmark, one run of entries (the revtex shape).
func runLandmarkDocument(language string) map[string]any {
	text := []any{map[string]any{"type": "text", "text": "x"}}
	nodes := map[string]any{
		"root": map[string]any{"id": "root", "type": "document", "children": []any{"s1"}},
		"s1":   map[string]any{"id": "s1", "type": "section", "children": []any{"h1", "p1", "e1", "e2"}},
		"h1":   map[string]any{"id": "h1", "type": "heading", "content": text},
		"p1":   map[string]any{"id": "p1", "type": "paragraph", "content": text},
		"e1":   map[string]any{"id": "e1", "type": "paragraph", "content": text},
		"e2":   map[string]any{"id": "e2", "type": "paragraph", "content": text},
	}
	return map[string]any{
		"root": "root", "nodes": nodes, "language": map[string]any{"tag": language},
		"main_block_order": []any{"h1", "p1", "e1", "e2"},
		"citations":        map[string]any{"entries": []any{map[string]any{"blocks": []any{"e1"}}, map[string]any{"blocks": []any{"e2"}}}},
	}
}

func hasLandmark(items []Item, name string) bool {
	for _, value := range items {
		if value.Landmark == name {
			return true
		}
	}
	return false
}

// A page with the run's entries but no wrapper misses the doc-bibliography landmark; the
// wrapper earns it, and a page in another language asks for none.
func TestBibliographyRunLandmarkItem(t *testing.T) {
	document := paperdoc.FromMap(runLandmarkDocument("en"))
	bare := []byte(`<html lang="en"><body><main id="main"><section id="s1"><p id="e1"></p></section></main></body></html>`)
	if !hasLandmark(landmarkItems(document, bare, true), "doc-bibliography") {
		t.Error("a run without its wrapper passed")
	}
	wrapped := []byte(`<html lang="en"><body><main id="main"><section id="s1">` +
		`<div id="bibliography" role="doc-bibliography" aria-label="References"><p id="e1"></p></div></section></main></body></html>`)
	if hasLandmark(landmarkItems(document, wrapped, true), "doc-bibliography") {
		t.Error("the wrapped run is reported")
	}
	if hasLandmark(landmarkItems(paperdoc.FromMap(runLandmarkDocument("de")), bare, true), "doc-bibliography") {
		t.Error("a German page is asked for the English wrapper")
	}
}
