package html

import (
	"strings"
	"testing"
)

// A run of page-numbered paragraphs after a "Contents" paragraph is a tight list; a lone numbered
// paragraph and the prose around it keep the page's paragraph spacing.
func TestContentsEntriesAreTight(t *testing.T) {
	text := func(value string) []any { return []any{map[string]any{"type": "text", "text": value}} }
	order := []any{"c", "e1", "e2", "e3", "prose", "lone"}
	nodes := map[string]any{}
	for id, value := range map[string]string{"c": "Contents", "e1": "1. Introduction 2", "e2": "2. Basics 5",
		"e3": "References 38", "prose": "Some text that ends here.", "lone": "Item 7"} {
		nodes[id] = map[string]any{"id": id, "type": "paragraph", "content": text(value)}
	}
	paper := testPaper(map[string]any{"main_block_order": order}, nodes)
	for id, want := range map[string]bool{"c": false, "e1": true, "e2": true, "e3": true, "prose": false, "lone": false} {
		if got := strings.Contains(paper.RenderNode(id), "data-toc-entry"); got != want {
			t.Errorf("%s: tight %v, want %v", id, got, want)
		}
	}
}

// An entry is set in as deep as the heading it copies, also under a "Contents" that is a heading.
func TestContentsEntriesAreSetInByTheirLevel(t *testing.T) {
	nodes, order := map[string]any{}, []any{}
	add := func(id, kind, counter, value string) {
		node := map[string]any{"id": id, "type": kind, "content": []any{map[string]any{"type": "text", "text": value}}}
		if counter != "" {
			node["semantics"] = map[string]any{"counter": counter}
		}
		nodes[id], order = node, append(order, id)
	}
	add("c", "heading", "", "Contents")
	add("e1", "paragraph", "", "1 Sheaves 2")
	add("e2", "paragraph", "", "1.1 Stalks 5")
	add("e3", "paragraph", "", "Not a heading 6")
	add("h1", "heading", "section", "1 Sheaves")
	add("h2", "heading", "subsection", "1.1 Stalks")
	paper := testPaper(map[string]any{"main_block_order": order}, nodes)
	for id, depth := range map[string]string{"e1": "0", "e2": "1", "e3": "1"} {
		if got := paper.RenderNode(id); !strings.Contains(got, `data-toc-entry="`+depth+`"`) {
			t.Errorf("%s: want depth %s in %s", id, depth, got)
		}
	}
}
