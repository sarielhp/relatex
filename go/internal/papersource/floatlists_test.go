// suite: unit
package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestFloatsAtAPageTopLeaveTheListTheyLandIn(t *testing.T) {
	words := "words"
	node := func(kind string, children ...string) *paperdoc.Node {
		return &paperdoc.Node{Type: kind, Children: children}
	}
	text := func() *paperdoc.Node {
		return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &words}}}
	}
	for name, test := range map[string]struct {
		float linePlace
		root  []string
	}{
		"at the top of the next page": {linePlace{2, 80}, []string{"list", "f1", "f2", "end"}},
		"below the words of the item": {linePlace{1, 650}, []string{"list", "end"}},
	} {
		document := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{
			"root": node("document", "list", "end"), "list": node("ordered_list", "i1", "i2"),
			"i1": node("list_item", "p1", "f1", "f2"), "i2": node("list_item", "p2"),
			"f1": node("figure_float", "c1"), "f2": node("table_float", "c2"), "c1": text(), "c2": text(), "p1": text(), "p2": text(), "end": text()}}
		for id, n := range document.Nodes {
			n.ID = id
		}
		liftFloats(document, map[string]linePlace{"p1": {1, 600}, "c1": test.float, "c2": {test.float.page, test.float.base + 20}, "p2": {2, 300}, "end": {2, 400}}, nil)
		if got := document.Nodes["root"].Children; !slices.Equal(got, test.root) {
			t.Errorf("%s: %v, want %v", name, got, test.root)
		}
	}
}

// A figure of the source behind the list stands behind it, although it is printed below its last words; one of the last item stays.
func TestFloatsWrittenBehindAListLeaveIt(t *testing.T) {
	words := "words"
	for name, test := range map[string]struct {
		parent int64
		root   []string
	}{
		"behind the list":         {0, []string{"list", "figure", "end"}},
		"in the item":             {3, []string{"list", "end"}},
		"not known by its parent": {-1, []string{"list", "end"}},
	} {
		text := func() *paperdoc.Node {
			return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &words}}}
		}
		document := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{
			"root": {Type: "document", Children: []string{"list", "end"}}, "list": {Type: "ordered_list", Children: []string{"item"}},
			"item": {Type: "list_item", Children: []string{"words", "figure"}}, "figure": {Type: "figure_float", Children: []string{"drawn"}},
			"words": text(), "drawn": text(), "end": text()}}
		for id, n := range document.Nodes {
			n.ID = id
		}
		document.Nodes["list"].Provenance.InspectionKey = "main/structure:1"
		document.Nodes["figure"].Semantics = &paperdoc.Semantics{Entity: new(int64(4))}
		opened := map[int64]int64{1: 0, 3: 1, 4: test.parent}
		if test.parent < 0 {
			delete(opened, 4)
		}
		liftFloats(document, map[string]linePlace{"words": {1, 100}, "drawn": {1, 200}, "end": {1, 300}}, opened)
		if got := document.Nodes["root"].Children; !slices.Equal(got, test.root) {
			t.Errorf("%s: %v, want %v", name, got, test.root)
		}
	}
}

// A figure the source has behind a proof stands behind it when nothing of the proof follows; one of the proof, or one between its blocks, stays.
func TestFloatsBehindAnEndedProofLeaveIt(t *testing.T) {
	words := "words"
	for name, test := range map[string]struct {
		parent int64
		proof  []string
		root   []string
	}{
		"behind the proof":       {0, []string{"words", "figure"}, []string{"proof", "figure", "end"}},
		"set in the proof":       {1, []string{"words", "figure"}, []string{"proof", "end"}},
		"between two paragraphs": {0, []string{"words", "figure", "more"}, []string{"proof", "end"}},
	} {
		text := func() *paperdoc.Node {
			return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &words}}}
		}
		document := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{
			"root": {Type: "document", Children: []string{"proof", "end"}}, "proof": {Type: "proof", Children: test.proof},
			"figure": {Type: "figure_float", Children: []string{"drawn"}}, "words": text(), "more": text(), "drawn": text(), "end": text()}}
		for id, n := range document.Nodes {
			n.ID = id
		}
		document.Nodes["proof"].Provenance.InspectionKey = "main/structure:1"
		document.Nodes["figure"].Semantics = &paperdoc.Semantics{Entity: new(int64(4))}
		liftFloats(document, map[string]linePlace{"words": {1, 100}, "drawn": {1, 200}, "more": {1, 250}, "end": {1, 300}}, map[int64]int64{1: 0, 4: test.parent})
		if got := document.Nodes["root"].Children; !slices.Equal(got, test.root) {
			t.Errorf("%s: %v, want %v", name, got, test.root)
		}
	}
}
