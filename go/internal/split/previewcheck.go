package split

import (
	"fmt"
	"strings"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// placed is an element with an id and its parent.
type placed struct{ element, parent *pagetree.Node }

// elements are the page's elements with an id, each with its parent.
func (p *checkedPage) elements() map[string]placed {
	found := map[string]placed{}
	var visit func(parent, n *pagetree.Node)
	visit = func(parent, n *pagetree.Node) {
		if n.Name == "" {
			return
		}
		if id, ok := n.Attr("id"); ok {
			found[id] = placed{n, parent}
		}
		for _, child := range n.Children {
			visit(n, child)
		}
	}
	visit(nil, p.body)
	return found
}

// faithfulPreviews: each preview entry of the file is a copy of its target in the page, ids left
// out and links into other files read as links to their ids: the target, and for a heading at most
// the two elements that follow it before the next heading. A preview of an id the page lacks, or
// one that shows anything else, is unfaithful.
func (p *checkedPage) faithfulPreviews(name string, ids map[string]map[string]bool, pageIDs map[string]bool,
	elements map[string]placed) error {
	for _, template := range p.previews {
		copied := pagetree.Clone(template)
		resolver := &checkedPage{body: copied}
		if err := resolver.resolve(name, ids, pageIDs); err != nil {
			return fmt.Errorf("%s: a preview: %w", name, err)
		}
		for _, entry := range copied.Children {
			if entry.Name == "" && strings.TrimSpace(entry.Text) == "" {
				continue
			}
			if err := faithfulPreview(entry, elements); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}

func faithfulPreview(entry *pagetree.Node, elements map[string]placed) error {
	id, ok := entry.Attr(PreviewTargetAttribute)
	found, known := elements[id]
	if entry.Name != "div" || !ok || !known {
		return fmt.Errorf("a preview names no element of the page (%q)", id)
	}
	wanted := previewTargets(found.element, found.parent)
	shown := []*pagetree.Node{}
	for _, child := range entry.Children {
		if child.Name != "" {
			shown = append(shown, child)
		}
	}
	if len(shown) != len(wanted) {
		return fmt.Errorf("the preview of #%s shows %d elements, not %d", id, len(shown), len(wanted))
	}
	for index, target := range wanted {
		copied := pagetree.Clone(target)
		stripIDs(copied)
		if pagetree.HTML(copied) != pagetree.HTML(shown[index]) {
			return fmt.Errorf("the preview of #%s differs from the page", id)
		}
	}
	return nil
}

// previewTargets are what a preview of target shows: the target, and for a heading the elements
// after it, at most two, up to the next heading.
func previewTargets(target, parent *pagetree.Node) []*pagetree.Node {
	nodes := []*pagetree.Node{target}
	if !isHeading(target) || parent == nil {
		return nodes
	}
	following := false
	for _, sibling := range parent.Children {
		switch {
		case sibling == target:
			following = true
		case !following || sibling.Name == "":
		case isHeading(sibling) || holdsHeading(sibling) || len(nodes) == 3:
			return nodes
		default:
			nodes = append(nodes, sibling)
		}
	}
	return nodes
}

// holdsHeading: the element holds a heading, a section of its own (a part's chapter, a chapter's
// section): a heading's preview ends before it, so a part's preview never copies its chapters
// (books/0007: the introduction's links to Parts I and II copied both parts, 13.8 MB of its 14.5 MB).
func holdsHeading(n *pagetree.Node) bool {
	found := false
	n.Walk(func(element *pagetree.Node) { found = found || isHeading(element) })
	return found
}
