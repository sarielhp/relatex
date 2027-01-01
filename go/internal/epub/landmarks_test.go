package epub

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// The start of the content is the page behind the Roman ones of a front matter, the first document where there are none.
func TestTheContentStartsBehindTheFrontMatter(t *testing.T) {
	for want, labels := range map[string]string{"index.xhtml": "1 2 3", "f2": "i ii 1 2", "f3": "1 i ii 1", "f4": "i ii iii iv A-1"} {
		var pages []pageEntry
		for index, label := range strings.Fields(labels) {
			pages = append(pages, pageEntry{label: label, href: "f" + string(rune('0'+index))})
		}
		if got := startOfContent(pages); got != want {
			t.Errorf("%s: %s, want %s", labels, got, want)
		}
	}
}

// A bibliography without a section of its own is its own landmark, not the section around it.
func TestTheBibliographyLandmarkIsItsWrapper(t *testing.T) {
	element := func(name, id string, children ...*pagetree.Node) *pagetree.Node {
		return &pagetree.Node{Name: name, Attrs: []pagetree.Attribute{{Name: "id", Value: id}}, Children: children}
	}
	entry := element("p", "b1")
	entry.Attrs = append(entry.Attrs, pagetree.Attribute{Name: "data-bibliography-entry", Value: "b1"})
	wrapper := element("div", "references", entry)
	section := element("section", "discussion", wrapper)
	if got := entryContainer(section, nil); got != "discussion" {
		t.Errorf("entries in a section: %s", got)
	}
	wrapper.Attrs = append(wrapper.Attrs, pagetree.Attribute{Name: "role", Value: "doc-bibliography"})
	if got := entryContainer(section, nil); got != "references" {
		t.Errorf("entries in their wrapper: %s", got)
	}
}
