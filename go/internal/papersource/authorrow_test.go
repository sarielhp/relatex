// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestBoxesOfOneLineStandBesideEachOther(t *testing.T) {
	box := func(id string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "table_grid"}}}
	}
	words := "Words"
	document := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"a", "b", "c", "d", "text", "e", "s"}},
		"a":    box("a"), "b": box("b"), "c": box("c"), "d": box("d"), "e": box("e"),
		"text": {ID: "text", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &words}}},
		"s":    {ID: "s", Type: "section"},
	}}
	at := func(left, right float64) []reading.Extent { return []reading.Extent{{Left: left, Right: right}} }
	lines := map[string][]reading.Extent{"a": at(100, 200), "b": at(300, 400), "c": at(100, 200), "d": at(300, 400), "e": at(450, 500)}
	first, second := linePlace{1, 100}, linePlace{1, 180}
	markBesideBoxes(document, lines, map[string]linePlace{"a": first, "b": first, "c": second, "d": second, "e": second})
	for id, want := range map[string]bool{"a": false, "b": true, "c": false, "d": true, "e": false} {
		if document.Nodes[id].Beside != want {
			t.Errorf("%s: beside %v, want %v", id, document.Nodes[id].Beside, want)
		}
	}
}
