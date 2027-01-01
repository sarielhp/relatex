package typstheadings

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// The paragraphs behind "Contents" are entries when they copy the words of one heading and end in a page number; a
// line that copies none, or a title two headings share, stays text, and so does everything behind the next heading.
func TestContentsEntriesCopyOneHeading(t *testing.T) {
	nodes := map[string]*paperdoc.Node{}
	doc := &paperdoc.Document{}
	add := func(id, kind, text string) {
		nodes[id] = &paperdoc.Node{ID: id, Type: kind, Content: []*paperdoc.Span{headingTestSpan(text, "n", "m", "serif")}}
		doc.MainBlockOrder = append(doc.MainBlockOrder, id)
	}
	add("title", "heading", "Contents")
	add("one", "paragraph", "1 Introduction . . . . 3")
	add("two", "paragraph", "1.1 The model in 1998 iv")
	add("twice", "paragraph", "Proof 5")
	add("none", "paragraph", "Figures were drawn in 2020")
	add("h1", "heading", "1. Introduction")
	add("late", "paragraph", "1 Introduction 3")
	add("h2", "heading", "1.1 The Model in 1998")
	add("h3", "heading", "Proof")
	add("h4", "heading", "Proof")
	ctx := core.New(core.DocFacts{Document: doc, Nodes: nodes}, headingInlineRenderer{})
	headings(ctx).headingInfo = map[string]*headingInfo{
		"h1": {level: 1}, "h2": {level: 2}, "h3": {level: 1}, "h4": {level: 1},
	}
	list := indexContents(ctx)
	for id, want := range map[string]contentsEntry{
		"one": {heading: "h1", end: 14, number: "3"},
		"two": {heading: "h2", depth: 1, end: 21, number: "iv"},
	} {
		if got := list.entries[id]; got != want {
			t.Errorf("%s = %+v, want %+v", id, got, want)
		}
	}
	if len(list.entries) != 2 || len(list.anchors) != 2 {
		t.Errorf("entries %v, anchors %v, want two of each", list.entries, list.anchors)
	}
}

// An entry with other words than its heading, a short title or a part's without "Part", leads to the one with its number when its page is
// right; one whose number is another page's is text, though a heading has its words.
func TestContentsEntriesByNumberAndPage(t *testing.T) {
	nodes := map[string]*paperdoc.Node{}
	doc := &paperdoc.Document{}
	add := func(id, kind, text, number string) {
		nodes[id] = &paperdoc.Node{ID: id, Type: kind, Content: []*paperdoc.Span{headingTestSpan(text, "n", "m", "serif")}}
		if number != "" {
			nodes[id].Semantics = &paperdoc.Semantics{PrintedNumber: &number}
		}
		doc.MainBlockOrder = append(doc.MainBlockOrder, id)
	}
	add("title", "heading", "Contents", "")
	add("part", "paragraph", "II More 3", "")
	add("short", "paragraph", "4 Grids 5", "")
	add("other", "paragraph", "5 Trees 9", "")
	add("results", "paragraph", "Results 11", "")
	add("last", "paragraph", "Index 20", "")
	add("signs", "paragraph", "B Signs 23", "")
	add("h1", "heading", "Part II More", "II")
	add("h2", "heading", "4 Grids: closest pairs", "4.")
	add("h3", "heading", "5 Trees and forests", "5")
	add("h4", "heading", "Results", "")
	add("h5", "heading", "Index", "")
	add("a1", "heading", "Appendix More", "Appendix")
	add("a2", "heading", "Appendix Signs", "")
	ctx := core.New(core.DocFacts{Document: doc, Nodes: nodes}, headingInlineRenderer{})
	headings(ctx).headingInfo = map[string]*headingInfo{"h1": {level: 1}, "h2": {level: 1}, "h3": {level: 1}, "h4": {level: 1}, "h5": {level: 1}, "a1": {level: 1}, "a2": {level: 1}}
	ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"h1": {5}, "h2": {7}, "h3": {12}, "h4": {15}, "h5": {22}, "a1": {24}, "a2": {25}})
	ctx.Page.FolioOffset = -2
	entries := indexContents(ctx).entries
	for id, want := range map[string]string{"part": "h1", "short": "h2", "other": "", "results": "", "last": "h5", "signs": "a2"} {
		if got := entries[id].heading; got != want {
			t.Errorf("%s leads to %q, want %q", id, got, want)
		}
	}
}
