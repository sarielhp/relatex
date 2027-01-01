package core

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Note numbering plans, labels and counts per pass; descriptions are a block's own and skip repeats; the abstract flag
// holds what it was told.
func TestNoteNumbersDescriptionsAndAbstract(t *testing.T) {
	notes := &NoteNumbers{}
	notes.Reset()
	notes.Plan("n1", "1")
	if directive, ok := notes.Directive("n1"); !ok || directive.Mode != nil {
		t.Fatal("planned directive missing, or a number names its pattern")
	}
	for _, mark := range []string{"a", "b"} {
		if directive := notes.Plan("n"+mark, mark); directive.Mode == nil || directive.Mode.Pattern != "a" {
			t.Errorf("note %s names no pattern", mark)
		}
	}
	notes.SetLabel("n1", "fn-1")
	if label, ok := notes.Label("n1"); !ok || label != "fn-1" || notes.LabelCount() != 1 {
		t.Fatal("label wrong")
	}
	notes.Reset()
	if _, ok := notes.Label("n1"); ok || notes.LabelCount() != 0 {
		t.Fatal("Reset kept a label")
	}
	descriptions := &Descriptions{}
	descriptions.Add("a")
	_, end := descriptions.Block()
	descriptions.Add("b")
	descriptions.Add("b")
	if inner := end(true); len(inner) != 0 { // left for the next block
		t.Fatalf("inner %v", inner)
	}
	waited, end := descriptions.Block()
	if inner := end(false); len(inner) != 0 || !slices.Equal(waited, []string{"b"}) {
		t.Fatalf("inner %v waited %v", inner, waited)
	}
	if all := descriptions.All(); !slices.Equal(all, []string{"a"}) {
		t.Fatalf("restored %v", all)
	}
	abstract := &AbstractState{}
	abstract.SetOpen(true)
	if !abstract.Open() {
		t.Fatal("abstract not open")
	}
}

// Typst counts the footnotes as it meets them: those the text calls are planned in the order of their calls, the others where they stand.
func TestNotesArePlannedAsCalled(t *testing.T) {
	call := func(id string) *paperdoc.Span { return &paperdoc.Span{Type: "note_reference", Target: &id} }
	doc := &paperdoc.Document{Root: "d", NoteOrder: []string{"t", "one", "m", "two"}, Nodes: map[string]*paperdoc.Node{
		"d": {ID: "d", Type: "document", Children: []string{"p", "q"}},
		"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{call("two"), call("one"), call("two")}},
		"q": {ID: "q", Type: "paragraph", Content: []*paperdoc.Span{call("one")}},
	}}
	ctx := &Ctx{Doc: DocFacts{Document: doc, Nodes: doc.Nodes}}
	if got := ctx.notesAsCalled(); !slices.Equal(got, []string{"t", "two", "m", "one"}) {
		t.Fatalf("%v", got)
	}
	// A table that floats to the head of the page calls its notes before the text does.
	grid := &paperdoc.Grid{Cells: []*paperdoc.Cell{{Content: []*paperdoc.Span{call("one")}}}}
	doc.Nodes["p"].Content = []*paperdoc.Span{{Type: "table_grid", Grid: grid}, call("two")}
	if got := ctx.notesAsCalled(); !slices.Equal(got, []string{"t", "one", "m", "two"}) {
		t.Fatalf("with a table: %v", got)
	}
}
