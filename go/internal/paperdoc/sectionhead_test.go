package paperdoc

import (
	"slices"
	"testing"
)

func sectionNodes(children ...string) map[string]*Node {
	nodes := map[string]*Node{}
	for _, id := range children {
		nodes[id] = &Node{ID: id, Type: "paragraph"}
	}
	return nodes
}

// A section whose first page reads material before its heading keeps that material, before the
// section: the heading still opens the section (HeadingsObserved).
func TestOpenSectionsWithHeadingsMovesTheMaterialBeforeTheHeading(t *testing.T) {
	b := testBuilder(nil)
	b.nodes = sectionNodes("p1", "p2", "heading", "body")
	b.nodes["root"] = &Node{ID: "root", Type: "document", Children: []string{"p1", "sec"}}
	b.nodes["sec"] = &Node{ID: "sec", Type: "section", Children: []string{"p2", "heading", "body"}}
	b.nodes["heading"] = &Node{ID: "heading", Type: "heading"}
	b.order = []string{"root", "p1", "sec", "p2", "heading", "body"}
	b.openSectionsWithHeadings()
	if got := b.nodes["root"].Children; !slices.Equal(got, []string{"p1", "p2", "sec"}) {
		t.Fatalf("root children = %v, want the pre-heading block before the section", got)
	}
	if got := b.nodes["sec"].Children; !slices.Equal(got, []string{"heading", "body"}) {
		t.Fatalf("section children = %v, want the heading first", got)
	}
}

// A section that already opens with its heading, or has none, keeps its children.
func TestOpenSectionsWithHeadingsLeavesOtherSections(t *testing.T) {
	b := testBuilder(nil)
	b.nodes = sectionNodes("root", "heading", "body", "other")
	b.nodes["root"] = &Node{ID: "root", Type: "document", Children: []string{"sec", "open"}}
	b.nodes["sec"] = &Node{ID: "sec", Type: "section", Children: []string{"heading", "body"}}
	b.nodes["heading"] = &Node{ID: "heading", Type: "heading"}
	b.nodes["open"] = &Node{ID: "open", Type: "section", Children: []string{"other"}}
	b.order = []string{"root", "sec", "heading", "body", "open", "other"}
	b.openSectionsWithHeadings()
	if got := b.nodes["root"].Children; !slices.Equal(got, []string{"sec", "open"}) {
		t.Fatalf("root children = %v, want them unchanged", got)
	}
	if got := b.nodes["sec"].Children; !slices.Equal(got, []string{"heading", "body"}) {
		t.Fatalf("section children = %v, want them unchanged", got)
	}
	if got := b.nodes["open"].Children; !slices.Equal(got, []string{"other"}) {
		t.Fatalf("headingless section children = %v, want them unchanged", got)
	}
}
