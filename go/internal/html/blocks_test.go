package html

import (
	"strings"
	"testing"
)

func blockDocument(semantics map[string]any) *Paper {
	nodes := map[string]any{
		"b": map[string]any{"id": "b", "type": "theorem", "children": []any{"t", "p"}, "semantics": semantics},
		"t": map[string]any{"id": "t", "type": "paragraph", "children": []any{}, "content": []any{map[string]any{"type": "text", "text": "Title"}}},
		"p": map[string]any{"id": "p", "type": "paragraph", "children": []any{}, "content": []any{map[string]any{"type": "text", "text": "Body"}}},
	}
	return testPaper(nil, nodes)
}

// A beamer block is a theorem box named by its title paragraph; its family names its border
// (decision 083, amendment 1).
func TestBlockIsAGroupNamedByItsTitle(t *testing.T) {
	paper := blockDocument(map[string]any{"kind": "theorem", "beamer_block": "alerted"})
	html := paper.RenderNode("b")
	for _, want := range []string{`data-structure="theorem"`, `class="theorem block block-alerted"`, `role="group" aria-labelledby="t"`, `>Title<`, `>Body<`} {
		if !strings.Contains(html, want) {
			t.Errorf("block lacks %s: %s", want, html)
		}
	}
	if !strings.Contains(paper.stylesheet(), ".block-alerted") {
		t.Error("the stylesheet lacks the block families")
	}
}

// An untitled block has no title to name it, its family does; an unknown family reads as a plain block; a
// theorem is no block, and a page without blocks keeps its stylesheet.
func TestUntitledUnknownAndOrdinaryTheorems(t *testing.T) {
	untitled := blockDocument(map[string]any{"kind": "theorem", "beamer_block": "custom", "untitled": true}).RenderNode("b")
	if strings.Contains(untitled, "aria-labelledby") || !strings.Contains(untitled, `class="theorem block" role="group" aria-label="Block"`) {
		t.Errorf("untitled block = %s", untitled)
	}
	theorem := blockDocument(map[string]any{"kind": "theorem", "environment": "theorem"})
	if html := theorem.RenderNode("b"); !strings.HasPrefix(html, `<div id="b" data-structure="theorem" class="theorem">`) {
		t.Errorf("theorem = %s", html)
	}
	if strings.Contains(theorem.stylesheet(), ".block-alerted") {
		t.Error("a page without blocks carries the block stylesheet")
	}
}
