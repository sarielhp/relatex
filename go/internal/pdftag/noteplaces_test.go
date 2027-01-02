package pdftag

import (
	"strings"
	"testing"
)

func text(id, words string, notes ...string) node {
	n := node{ID: id, Type: "paragraph", Content: []contentItem{{Type: "text", Text: words}}}
	for _, note := range notes {
		n.Content = append(n.Content, contentItem{Type: "note_reference", Text: "1", Target: note})
	}
	return n
}

// outline writes a tree as roles and leaves: "Sect(p FENote(q))".
func outline(element *selem) string {
	name := element.role
	if element.leaf != "" {
		name = element.leaf
	}
	var kids []string
	for _, kid := range element.kids {
		kids = append(kids, outline(kid))
	}
	if len(kids) == 0 {
		return name
	}
	return name + "(" + strings.Join(kids, " ") + ")"
}

func placed(t *testing.T, notes []string, order []string, nodes ...node) string {
	t.Helper()
	doc := &document{Root: "d", NoteOrder: notes, BlockOrder: order, Nodes: map[string]node{}}
	for _, n := range nodes {
		doc.Nodes[n.ID] = n
	}
	b := newBuilder(doc)
	root := b.build("d")[0]
	root.kids = append(root.kids, b.notes()...)
	b.placeNotes(root)
	return outline(root)
}

func TestNotesFollowTheParagraphThatCallsThem(t *testing.T) {
	got := placed(t, []string{"n", "m", "u"}, []string{"a", "b", "c", "x", "y", "z"},
		node{ID: "d", Type: "document", Children: []string{"s", "c"}},
		node{ID: "s", Type: "section", Children: []string{"a", "b"}},
		text("a", "First", "n", "m"), text("b", "Second", "n"), text("c", "Last"),
		node{ID: "n", Type: "note", Children: []string{"x"}}, text("x", "One."),
		node{ID: "m", Type: "note", Children: []string{"y"}}, text("y", "Two."),
		node{ID: "u", Type: "note", Children: []string{"z"}}, text("z", "Supported by a grant."))
	if want := "Document(Sect(a FENote(x) FENote(y) b) c FENote(z))"; got != want {
		t.Errorf("tree %s, want %s", got, want)
	}
}

func TestANoteStaysInItsListItem(t *testing.T) {
	got := placed(t, []string{"n"}, []string{"a", "b", "x"},
		node{ID: "d", Type: "document", Children: []string{"l"}},
		node{ID: "l", Type: "unordered_list", Children: []string{"i", "j"}},
		node{ID: "i", Type: "list_item", Children: []string{"a"}}, node{ID: "j", Type: "list_item", Children: []string{"b"}},
		text("a", "Item", "n"), text("b", "Other"),
		node{ID: "n", Type: "note", Children: []string{"x"}}, text("x", "One."))
	if !strings.Contains(got, "LBody(a FENote(x))") {
		t.Errorf("tree %s", got)
	}
}

// A note does not come between a paragraph's words and the formula they lead to.
func TestANoteWaitsForTheEndOfTheParagraph(t *testing.T) {
	for next, want := range map[string]string{"where all are numbers.": "c", "The next paragraph.": "b"} {
		doc := &document{Root: "d", Nodes: map[string]node{
			"d": {ID: "d", Type: "document", Children: []string{"a", "b", "c", "e"}},
			"a": text("a", "The sum", "n"), "b": {ID: "b", Type: "display_math"}, "c": text("c", next), "e": text("e", "and more")}}
		if got := newBuilder(doc).lastPart("a"); got != want {
			t.Errorf("before %q the paragraph ends with %s, want %s", next, got, want)
		}
	}
}

// A formula that ends in a comma leads on, to a name or another formula too.
func TestANoteWaitsBehindAFormulaThatEndsInAComma(t *testing.T) {
	for sign, want := range map[string]string{",": "c", ".": "b", "0": "b", "&gt;": "b"} {
		doc := &document{Root: "d", Nodes: map[string]node{
			"d": {ID: "d", Type: "document", Children: []string{"a", "b", "c", "e"}},
			"a": text("a", "If", "n"), "b": {ID: "b", Type: "display_math", Children: []string{"m"}},
			"m": {ID: "m", Type: "math", MathML: "<math><mi>x</mi><mo>" + sign + "</mo>\n</math>"},
			"c": text("c", "Alice wins."), "e": text("e", "She is glad.")}}
		if got := newBuilder(doc).lastPart("a"); got != want {
			t.Errorf("after %q the paragraph ends with %s, want %s", sign, got, want)
		}
	}
}

func TestANoteCalledInAFloatFollowsIt(t *testing.T) {
	caption := &selem{role: "Caption"}
	float := &selem{role: "Aside", kids: []*selem{{role: "Sect", kids: []*selem{caption}}}}
	parents := map[*selem]*selem{}
	adoptAll(&selem{role: "Document", kids: []*selem{float}}, parents)
	if got := notePlace(caption, parents); got != float {
		t.Errorf("place %+v", got)
	}
	if got := notePlace(&selem{role: "P"}, parents); got != nil {
		t.Errorf("an element outside of the tree has the place %+v", got)
	}
}

// The authors of a title page are the cells of a layout grid, each a paragraph: a note follows its author.
func TestANoteFollowsItsAuthor(t *testing.T) {
	cell := func(id, name, note string) tableCell {
		return tableCell{ID: id, Content: text(id, name, note).Content}
	}
	grid := &tableGrid{Cells: []tableCell{cell("a", "Ada", "n"), cell("b", "Bea", "m")}}
	doc := &document{Root: "d", BlockOrder: []string{"p"}, Nodes: map[string]node{
		"d": {ID: "d", Type: "document", Children: []string{"p"}},
		"p": {ID: "p", Type: "paragraph", Content: []contentItem{{Type: "table_grid", Grid: grid}}}}}
	b := newBuilder(doc)
	b.leaf("P", "a")
	b.leaf("P", "b")
	callers := b.noteCallers()
	if callers["n"] != b.leaves["a"] || callers["m"] != b.leaves["b"] {
		t.Errorf("callers %+v", callers)
	}
	group := &selem{role: "Div", kids: []*selem{b.leaves["a"], b.leaves["b"]}}
	parents := map[*selem]*selem{}
	adoptAll(&selem{role: "Document", kids: []*selem{group}}, parents)
	if got := notePlace(callers["n"], parents); got != b.leaves["a"] {
		t.Errorf("place %+v", got)
	}
}

// The sentence ends with the formula (papers6/1440): the call is the paragraph behind it.
func TestANoteFollowsItsCallBehindAFormula(t *testing.T) {
	display := node{ID: "f", Type: "display_math", Children: []string{"m"}, Content: []contentItem{{Type: "math", Node: "m"}, {Type: "note_reference", Text: "1", Target: "n"}}}
	got := placed(t, []string{"n"}, []string{"a", "f", "b", "x"},
		node{ID: "d", Type: "document", Children: []string{"a", "f", "b"}}, text("a", "The sum is"), display,
		node{ID: "m", Type: "math", MathML: "<math><mi>c</mi></math>"}, text("b", "Another sentence."),
		node{ID: "n", Type: "note", Children: []string{"x"}}, text("x", "For all."))
	if want := "Document(a m f#c1 FENote(x) b)"; got != want {
		t.Errorf("tree %s, want %s", got, want)
	}
}
