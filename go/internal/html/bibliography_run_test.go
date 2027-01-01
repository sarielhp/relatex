package html

import (
	"strings"
	"testing"
)

// runPaper is a document whose references' section holds a paragraph, then the entries: no
// section landmark, but one run of entries.
func runPaper(language string) *Paper {
	text := func(value string) []any { return []any{map[string]any{"type": "text", "text": value}} }
	nodes := map[string]any{
		"root": map[string]any{"id": "root", "type": "document", "children": []any{"s1", "s2"}},
		"s1":   map[string]any{"id": "s1", "type": "section", "children": []any{"h1", "p1"}},
		"h1":   map[string]any{"id": "h1", "type": "heading", "content": text("1 Intro")},
		"p1":   map[string]any{"id": "p1", "type": "paragraph", "content": text("Intro.")},
		"s2":   map[string]any{"id": "s2", "type": "section", "children": []any{"h2", "ad", "e1", "e2"}},
		"h2":   map[string]any{"id": "h2", "type": "heading", "content": text("References")},
		"ad":   map[string]any{"id": "ad", "type": "paragraph", "content": text("References in print.")},
		"e1":   map[string]any{"id": "e1", "type": "paragraph", "content": text("[1] A. Author")},
		"e2":   map[string]any{"id": "e2", "type": "paragraph", "content": text("[2] B. Author")},
	}
	document := map[string]any{
		"root": "root", "nodes": nodes, "language": map[string]any{"tag": language},
		"main_block_order": []any{"h1", "p1", "h2", "ad", "e1", "e2"},
		"citations":        map[string]any{"entries": []any{map[string]any{"blocks": []any{"e1"}}, map[string]any{"blocks": []any{"e2"}}}},
	}
	return testPaper(document, nodes)
}

// A run of entries after prose is a doc-bibliography wrapper, named References.
func TestBibliographyRunIsAWrappedLandmark(t *testing.T) {
	page := runPaper("en").RenderNode("root")
	if strings.Contains(page, `aria-labelledby=`) {
		t.Errorf("the section became a landmark:\n%s", page)
	}
	if !strings.Contains(page, `<div id="bibliography" role="doc-bibliography" aria-label="References"><div role="list"><div role="listitem"><p id="e1"`) ||
		!strings.Contains(page, `</p></div></div></div></section>`) {
		t.Errorf("the run is not wrapped:\n%s", page)
	}
	if strings.Count(page, `role="doc-bibliography"`) != 1 {
		t.Errorf("landmarks:\n%s", page)
	}
}

// A page in another language gets no English wrapper; the entries stay as they were.
func TestBibliographyRunIsEnglishOnly(t *testing.T) {
	page := runPaper("de").RenderNode("root")
	if strings.Contains(page, `doc-bibliography`) {
		t.Errorf("a German page got the English wrapper:\n%s", page)
	}
	if !strings.Contains(page, `<section id="s2" data-structure="section" class="section"><h2 id="h2"`) ||
		!strings.Contains(page, `<div role="list"><div role="listitem"><p id="e1" data-block="paragraph" class="paragraph">`) {
		t.Errorf("the entries changed:\n%s", page)
	}
}

// The wrapper's id avoids an id the document already uses.
func TestBibliographyRunIdDoesNotCollide(t *testing.T) {
	paper := runPaper("en")
	paper.doc.Nodes["bibliography"] = testNode(map[string]any{"id": "bibliography", "type": "paragraph", "content": []any{}})
	if page := paper.RenderNode("root"); !strings.Contains(page, `<div id="bibliography-2" role="doc-bibliography" aria-label="References">`) {
		t.Errorf("the wrapper's id collides:\n%s", page)
	}
}
