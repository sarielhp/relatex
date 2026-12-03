// The bibliography's run of entries when no section holds it alone (decision 111): the entries
// that share a section with prose, or sit at the document's top level, still form one landmark.

package htmlkit

import (
	"fmt"
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// BibliographyRunOf is the parent and the first and last child (indices into the parent's
// children) of the bibliography entries' run in doc, and whether there is one: every entry
// block lies in one parent (a section, or the document itself) as one contiguous run of entry
// blocks or lists whose blocks all are entries, at least two of them, and no section landmark
// applies (BibliographySectionOf wins). A float among the entries does not break the run.
func BibliographyRunOf(doc *paperdoc.Document) (parent string, first, last int, ok bool) {
	if doc == nil || BibliographySectionOf(doc) != "" {
		return "", 0, 0, false
	}
	entries := entryBlocks(doc)
	if len(entries) < 2 {
		return "", 0, 0, false
	}
	parents := parentMap(doc.Nodes)
	first = -1
	for entry := range entries {
		top, owner, found := entryOwner(entry, doc.Nodes, parents)
		if !found || !onlyEntries(top, doc.Nodes, entries) {
			return "", 0, 0, false
		}
		if parent != "" && owner != parent {
			return "", 0, 0, false
		}
		parent = owner
		index := childIndex(doc.Nodes, parent, top)
		if index < 0 {
			return "", 0, 0, false
		}
		first, last = widenRun(first, last, index)
	}
	if !runCovers(doc.Nodes, parent, first, last, entries) {
		return "", 0, 0, false
	}
	return parent, first, last, true
}

// widenRun extends the run's first and last child indices to hold index.
func widenRun(first, last, index int) (int, int) {
	if first < 0 || index < first {
		first = index
	}
	if index > last {
		last = index
	}
	return first, last
}

// runCovers reports whether the parent's children from first to last are all floats or entries.
func runCovers(nodes map[string]*paperdoc.Node, parent string, first, last int, entries map[string]bool) bool {
	owner := nodes[parent]
	if owner == nil {
		return false
	}
	for index := first; index <= last; index++ {
		name := owner.Children[index]
		node := nodes[name]
		if node != nil && (floatBlocks[node.Type] || onlyEntries(name, nodes, entries)) {
			continue
		}
		return false
	}
	return true
}

// entryOwner walks up from an entry block through its lists to the child of the section or of the
// document that holds it.
func entryOwner(entry string, nodes map[string]*paperdoc.Node, parents map[string]string) (top, owner string, ok bool) {
	child := entry
	for range 1000 {
		above, found := parents[child]
		if !found {
			return "", "", false
		}
		node := nodes[above]
		if node == nil {
			return "", "", false
		}
		switch {
		case node.Type == "section" || node.Type == "document":
			return child, above, true
		case entryContainers[node.Type]:
			child = above
		default:
			return "", "", false
		}
	}
	return "", "", false
}

// childIndex is the position of child in the parent's children, or -1.
func childIndex(nodes map[string]*paperdoc.Node, parent, child string) int {
	node := nodes[parent]
	if node == nil {
		return -1
	}
	return slices.Index(node.Children, child)
}

// BibliographyIDOf is the wrapper's id in doc: "bibliography", or "bibliography-N" when the
// document already uses that id (a node, the contents or main).
func BibliographyIDOf(doc *paperdoc.Document) string {
	var nodes map[string]*paperdoc.Node
	if doc != nil {
		nodes = doc.Nodes
	}
	id := "bibliography"
	for suffix := 2; bibliographyIDTaken(nodes, id); suffix++ {
		id = fmt.Sprintf("bibliography-%d", suffix)
	}
	return id
}

func bibliographyIDTaken(nodes map[string]*paperdoc.Node, id string) bool {
	if id == ContentsID || id == MainID {
		return true
	}
	_, taken := nodes[id]
	return taken
}
