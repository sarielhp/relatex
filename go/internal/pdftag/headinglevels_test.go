package pdftag

import (
	"slices"
	"strings"
	"testing"
)

// A heading is one level below the sections around it, whatever level LaTeX gives it: a part and its chapters both have 1.
func TestTheLevelsOfHeadingsFollowTheSections(t *testing.T) {
	doc := &document{Nodes: map[string]node{}}
	add := func(id, kind string, children ...string) {
		n := node{ID: id, Type: kind, Children: children}
		n.Semantics.Level = 1
		doc.Nodes[id] = n
	}
	add("root", "document", "part", "sources")
	add("part", "section", "part-title", "chapter", "second")
	add("part-title", "heading")
	add("chapter", "section", "chapter-title", "deep")
	add("chapter-title", "heading")
	add("deep", "section", "deep-title")
	add("deep-title", "heading")
	add("second", "section", "second-title")
	add("second-title", "heading")
	add("sources", "section", "sources-title")
	add("sources-title", "heading")
	b := newBuilder(doc)
	var got []string
	var walk func(*selem)
	walk = func(element *selem) {
		if strings.HasPrefix(element.role, "H") {
			got = append(got, element.role)
		}
		for _, kid := range element.kids {
			walk(kid)
		}
	}
	for _, element := range b.build("root") {
		walk(element)
	}
	if want := []string{"H1", "H2", "H3", "H2", "H1"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// Run-in titles stand under each other as LaTeX ranks them; a heading of a section closes them all.
func TestRuninTitlesNestByTheirRank(t *testing.T) {
	b, got := &builder{}, []string{}
	b.enterHeading()
	title := func(rank int) {
		n := node{}
		n.Semantics.Level = rank
		got = append(got, b.runRole("P", n, run{title: true}))
	}
	for _, rank := range []int{2, 3, 4, 3, 2, 4} {
		title(rank)
	}
	b.enterHeading()
	title(3)
	if want := []string{"H2", "H3", "H4", "H3", "H2", "H3", "H2"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
