// suite: unit
package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestANoticeOfTheTitleStandsBeforeTheFirstSection(t *testing.T) {
	entity := func(id int64) *paperdoc.Semantics { return &paperdoc.Semantics{Entity: &id} }
	words := "Preprint."
	build := func(notice int64, kind string) *paperdoc.Document {
		text := []*paperdoc.Span{{Type: kind, Text: &words}}
		return &paperdoc.Document{Root: "root", MainBlockOrder: []string{"title", "p1", "words", "p2"}, Nodes: map[string]*paperdoc.Node{
			"root":  {ID: "root", Type: "document", Children: []string{"title", "s"}},
			"title": {ID: "title", Type: "paragraph"},
			"s":     {ID: "s", Type: "section", Semantics: entity(2), Children: []string{"p1", "float", "p2"}},
			"p1":    {ID: "p1", Type: "paragraph"}, "p2": {ID: "p2", Type: "paragraph"},
			"float": {ID: "float", Type: "figure_float", Semantics: entity(notice), Children: []string{"words"}},
			"words": {ID: "words", Type: "paragraph", Content: text},
		}}
	}
	moved := build(1, "text")
	noticesToFront(moved)
	if !slices.Equal(moved.Nodes["root"].Children, []string{"title", "float", "s"}) || !slices.Equal(moved.Nodes["s"].Children, []string{"p1", "p2"}) ||
		!slices.Equal(moved.MainBlockOrder, []string{"title", "words", "p1", "p2"}) {
		t.Errorf("children %v, order %v", moved.Nodes["root"].Children, moved.MainBlockOrder)
	}
	for name, kept := range map[string]*paperdoc.Document{"opened in the section": build(3, "text"), "a picture": build(1, "image")} {
		noticesToFront(kept)
		if !slices.Equal(kept.MainBlockOrder, []string{"title", "p1", "words", "p2"}) {
			t.Errorf("%s: moved to %v", name, kept.MainBlockOrder)
		}
	}
}

// Of two notices in two blocks the first in the document moves, whatever the order of the map of nodes.
func TestTheFirstOfTwoNoticesMoves(t *testing.T) {
	entity := func(id int64) *paperdoc.Semantics { return &paperdoc.Semantics{Entity: &id} }
	words := "Preprint."
	text := []*paperdoc.Span{{Type: "text", Text: &words}}
	for range 40 {
		document := &paperdoc.Document{Root: "root", MainBlockOrder: []string{"p1", "w1", "p2", "w2"}, Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"s"}},
			"s":    {ID: "s", Type: "section", Semantics: entity(3), Children: []string{"l1", "l2"}},
			"l1":   {ID: "l1", Type: "list", Children: []string{"p1", "f1"}}, "l2": {ID: "l2", Type: "list", Children: []string{"p2", "f2"}},
			"p1": {ID: "p1", Type: "paragraph"}, "p2": {ID: "p2", Type: "paragraph"},
			"f1": {ID: "f1", Type: "figure_float", Semantics: entity(1), Children: []string{"w1"}},
			"f2": {ID: "f2", Type: "figure_float", Semantics: entity(2), Children: []string{"w2"}},
			"w1": {ID: "w1", Type: "paragraph", Content: text}, "w2": {ID: "w2", Type: "paragraph", Content: text},
		}}
		noticesToFront(document)
		if !slices.Equal(document.Nodes["root"].Children, []string{"f1", "s"}) {
			t.Fatalf("children %v", document.Nodes["root"].Children)
		}
	}
}
