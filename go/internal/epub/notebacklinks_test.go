package epub

import (
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

func testNode(name string, attrs []pagetree.Attribute, children ...*pagetree.Node) *pagetree.Node {
	return &pagetree.Node{Name: name, Attrs: attrs, Children: children}
}

// A back link into a popup footnote goes to the footnote's reference, out of nested footnotes too;
// a back link to a citation in the text keeps its target.
func TestRetargetNoteBacklinks(t *testing.T) {
	attr := func(pairs ...string) []pagetree.Attribute {
		var attrs []pagetree.Attribute
		for i := 0; i < len(pairs); i += 2 {
			attrs = append(attrs, pagetree.Attribute{Name: pairs[i], Value: pairs[i+1]})
		}
		return attrs
	}
	ref := func(id, note string) *pagetree.Node {
		return testNode("a", attr("id", id, "role", "doc-noteref", "href", "#"+note))
	}
	note := func(id string, children ...*pagetree.Node) *pagetree.Node {
		return testNode("aside", attr("id", id, "epub:type", "footnote"), children...)
	}
	back := func(href string) *pagetree.Node {
		return testNode("a", attr("data-citation-backref", "", "href", href))
	}
	links := []*pagetree.Node{back("#cite-text"), back("#cite-note"), back("#cite-inner"), back("#cite-unreferenced")}
	root := testNode("body", nil,
		testNode("a", attr("id", "cite-text")),
		ref("call", "n1"),
		note("n1", testNode("a", attr("id", "cite-note")), ref("inner-call", "n2")),
		note("n2", testNode("a", attr("id", "cite-inner"))),
		note("n3", testNode("a", attr("id", "cite-unreferenced"))),
		testNode("p", nil, links...),
	)
	retargetNoteBacklinks(root)
	for i, want := range []string{"#cite-text", "#call", "#call", "#cite-unreferenced"} {
		if got, _ := links[i].Attr("href"); got != want {
			t.Errorf("link %d: %q, want %q", i, got, want)
		}
	}
}
