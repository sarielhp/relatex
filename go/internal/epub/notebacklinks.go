package epub

import (
	"strings"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// popupNotes is where the page's popup footnotes hold elements and where their references are.
type popupNotes struct {
	// holder is the footnote an element id lies in.
	holder map[string]string
	// reference is the id of a footnote's first reference.
	reference map[string]string
}

// retargetNoteBacklinks points a citation's back link whose citation lies in a popup footnote at
// the footnote's reference in the text: a reader hides the footnote, so following a link into it
// lands at the top of the chapter.
func retargetNoteBacklinks(root *pagetree.Node) {
	notes := popupNotes{holder: map[string]string{}, reference: map[string]string{}}
	var backlinks []*pagetree.Node
	root.Walk(func(n *pagetree.Node) {
		switch {
		case isPopupNote(n):
			notes.hold(n)
		case n.Name == "a" && hasAttr(n, "data-citation-backref"):
			backlinks = append(backlinks, n)
		}
		notes.refer(n)
	})
	for _, link := range backlinks {
		href, _ := link.Attr("href")
		if target, ok := notes.visible(strings.TrimPrefix(href, "#")); ok {
			link.SetAttr("href", "#"+target)
		}
	}
}

func isPopupNote(n *pagetree.Node) bool {
	kind, _ := n.Attr("epub:type")
	return n.Name == "aside" && kind == "footnote" && hasAttr(n, "id")
}

// hold records the elements inside a footnote.
func (notes popupNotes) hold(note *pagetree.Node) {
	id, _ := note.Attr("id")
	for _, child := range note.Children {
		child.Walk(func(n *pagetree.Node) {
			if inner, ok := n.Attr("id"); ok {
				notes.holder[inner] = id
			}
		})
	}
}

// refer records n as its footnote's reference when it is the first one with an id.
func (notes popupNotes) refer(n *pagetree.Node) {
	role, _ := n.Attr("role")
	if n.Name != "a" || role != "doc-noteref" {
		return
	}
	href, _ := n.Attr("href")
	note := strings.TrimPrefix(href, "#")
	if id, ok := n.Attr("id"); ok && notes.reference[note] == "" {
		notes.reference[note] = id
	}
}

// visible is the element outside every footnote that stands for a hidden one: the reference of
// the footnote holding it, followed out of footnotes inside footnotes. It reports false for an
// element that is not hidden, or whose footnote has no reference.
func (notes popupNotes) visible(id string) (string, bool) {
	target := id
	for range len(notes.holder) {
		note, hidden := notes.holder[target]
		if !hidden {
			return target, target != id
		}
		target = notes.reference[note]
		if target == "" {
			break
		}
	}
	return "", false
}
