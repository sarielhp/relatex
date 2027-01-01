package papersource

// suite: unit

import (
	"testing"

	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestIndexPlacesFollowTheirSpans(t *testing.T) {
	text := func(own string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &own} }
	entry := &paperdoc.Node{ID: "e", Type: "paragraph", Content: []*paperdoc.Span{text("  links, 12")}}
	words := &paperdoc.Node{ID: "w", Type: "paragraph", Content: []*paperdoc.Span{text("one"), text("two"), text("three")}}
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"e": entry, "w": words}, Index: &bookindex.Graph{
		Anchors: []bookindex.AnchorRecord{{Block: "w", Span: 1}, {Block: "w", Span: 2}, {Block: "gone", Span: 0}},
		Indexes: []bookindex.IndexRecord{{Entries: []bookindex.IndexEntry{{Locators: []bookindex.PlacedLocator{
			{Kind: "page", Text: "12", Placed: true, Block: "e", Span: 0, Start: 9}, {Kind: "page", Text: "3"}}}}}},
	}}
	places := indexPlaces(document)
	trimLineStarts(document)
	words.Content = []*paperdoc.Span{words.Content[0], text("new"), text("two, replaced"), words.Content[2]}
	followSpans(document, places)
	locator := document.Index.Indexes[0].Entries[0].Locators[0]
	if got := (*entry.Content[0].Text)[locator.Start:]; got != "12" {
		t.Errorf("the page number is %q", got)
	}
	if first, second := document.Index.Anchors[0].Span, document.Index.Anchors[1].Span; first != 1 || second != 3 {
		t.Errorf("anchors at %d and %d", first, second)
	}
}

func TestTrimmedLetters(t *testing.T) {
	for _, row := range []struct {
		before, now string
		want        int
	}{{" a, 1", "a, 1", 1}, {"a, 1", "a, 1 ", 0}, {"  a", "a ", 2}, {" a", "b", 0}, {"", "", 0}, {" ", "", 1}} {
		if got := trimmedLetters(row.before, row.now); got != row.want {
			t.Errorf("%q, %q: %d, not %d", row.before, row.now, got, row.want)
		}
	}
}
