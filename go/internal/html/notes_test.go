package html

import (
	"strings"
	"testing"
)

// A footnote's number, body text and return arrow flow together: the mark sits small and raised
// before the first paragraph, the return arrow follows the last word of the last paragraph on the
// same line, and unstyled symbol call marks are sized as superscripts too.
func TestNoteFlowStyle(t *testing.T) {
	for _, want := range []string{
		`a[data-kind="note_reference"] { vertical-align: .4rem; line-height: 0; }`,
		`a[data-kind="note_reference"]:not([data-text-style]) { font-size: .7em; }`,
		`aside[data-note] { margin: .75rem 0; }`,
		`aside[data-note] > [data-note-labels]:empty, aside[data-note] > [data-note-backlinks]:empty { display: none; }`,
		`aside[data-note] > [data-note-labels] { display: inline; margin-inline-end: .15rem; }`,
		`[data-note-label] { vertical-align: .3rem; line-height: 0; }`,
		`[data-note-label]:not(:has(> span)) { font-size: .6rem; }`,
		`[data-note-space] { font-size: 0; white-space: pre; }`,
		`[data-note-space] + [data-note-label] { margin-inline-start: .25em; }`,
		`aside[data-note] > [data-note-backlinks] { display: inline; }`,
		`aside[data-note] > [data-note-labels] + p:not([data-align]), aside[data-note] > p:not([data-align]):has(+ [data-note-backlinks]) { display: inline; }`,
		`aside[data-note]:has(> [data-note-labels] + p:not([data-align]) + p:not([data-align]) + [data-note-backlinks]) > [data-note-labels]:not(:empty) { float: inline-start; }`,
		`aside[data-note]:has(> [data-note-labels] + p:not([data-align]) + p:not([data-align]) + [data-note-backlinks]) > [data-note-labels] + p:not([data-align]) { display: block; margin: 0 0 .75rem; }`,
	} {
		if !strings.Contains(pageStyle, want) {
			t.Errorf("pageStyle missing note flow rule %q", want)
		}
	}
}

// Note markup keeps reading order (labels, children, backlinks), ids, accessible names and
// attributes intact across single-paragraph, multi-paragraph, symbol-marked, multi-callsite and
// structured notes.
func TestNoteRenderingPreservesOrderAndAttributes(t *testing.T) {
	doc := map[string]any{
		"root":             "doc",
		"main_block_order": []any{"body"},
		"note_order":       []any{"n1", "n2", "n3"},
		"nodes": map[string]any{
			"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"body"}},
			"body": map[string]any{
				"id": "body", "type": "paragraph",
				"content": []any{
					map[string]any{"type": "text", "text": "Text"},
					map[string]any{"type": "note_reference", "text": "∗", "target": "n1", "callsite": "c1"},
					map[string]any{"type": "note_reference", "text": "2", "target": "n2", "callsite": "c2a"},
					map[string]any{"type": "note_reference", "text": "2", "target": "n2", "callsite": "c2b"},
					map[string]any{"type": "note_reference", "text": "Note", "target": "n3", "callsite": "c3"},
				},
			},
			"n1": map[string]any{
				"id": "n1", "type": "note", "number": "*",
				"labels":    []any{map[string]any{"text": "∗", "block": "p1", "math": "m1"}},
				"callsites": []any{map[string]any{"id": "c1", "block": "body"}},
				"children":  []any{"p1"},
			},
			"p1": map[string]any{"id": "p1", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Symbol note."}}},
			"n2": map[string]any{
				"id": "n2", "type": "note", "number": "2",
				"labels":    []any{map[string]any{"text": "2", "block": "p2a"}},
				"callsites": []any{map[string]any{"id": "c2a", "block": "body"}, map[string]any{"id": "c2b", "block": "body"}},
				"children":  []any{"p2a", "p2b"},
			},
			"p2a": map[string]any{"id": "p2a", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "First paragraph."}}},
			"p2b": map[string]any{"id": "p2b", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Second paragraph."}}},
			"n3": map[string]any{
				"id": "n3", "type": "note", "number": "Note",
				"labels":    []any{map[string]any{"text": "Note", "block": "p3"}},
				"callsites": []any{map[string]any{"id": "c3", "block": "body"}},
				"children":  []any{"p3", "list3"},
			},
			"p3":    map[string]any{"id": "p3", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Intro:"}}},
			"list3": map[string]any{"id": "list3", "type": "unordered_list", "children": []any{"li3"}},
			"li3":   map[string]any{"id": "li3", "type": "list_item", "children": []any{"lip3"}},
			"lip3":  map[string]any{"id": "lip3", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "• Item"}}},
		},
	}
	page := testPaper(doc, nil).Render()
	for _, want := range []string{
		`<a id="c1" data-kind="note_reference" role="doc-noteref" href="#n1" aria-label="Footnote ∗">∗</a>`,
		`<aside id="n1" data-note="*" role="doc-footnote" aria-label="Footnote *" tabindex="-1">` +
			`<div data-note-labels><span data-note-label data-block-target="p1" id="m1">∗</span><span data-note-space> </span></div>` +
			`<p id="p1" data-block="paragraph" class="paragraph"><span data-kind="text">Symbol note.</span></p>` +
			`<div data-note-backlinks><a data-note-backref role="doc-backlink" href="#c1" aria-label="Back to the reference for footnote *">↩</a></div></aside>`,
		`data-note-position="1"`, `data-note-position="2"`,
		`<aside id="n3" data-note="Note" role="doc-footnote" aria-label="Footnote Note" tabindex="-1">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page missing %s", want)
		}
	}
	// Reading order inside n2 stays: labels before p2a before p2b before backlinks.
	lPos, p1Pos, p2Pos, bPos := strings.Index(page, `data-block-target="p2a"`), strings.Index(page, `id="p2a"`),
		strings.Index(page, `id="p2b"`), strings.Index(page, `href="#c2a"`)
	if !(lPos > 0 && lPos < p1Pos && p1Pos < p2Pos && p2Pos < bPos) {
		t.Errorf("unexpected note order: label=%d p1=%d p2=%d back=%d", lPos, p1Pos, p2Pos, bPos)
	}
}
