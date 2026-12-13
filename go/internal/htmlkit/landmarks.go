// The page's landmarks the HTML outputs and the accessibility report share (plan accessibility
// §7.2.3, decisions 095, 102): the ids of the contents and the main element, and the section the
// bibliography is, a doc-bibliography landmark.

package htmlkit

import "github.com/sarielhp/relatex/internal/paperdoc"

// ContentsID is the id of the table of contents at the end of the page, the one page anchor
// that is not a document node (the browser checks expect it when the document has headings).
const ContentsID = "contents"

// MainID is the id of the page's main element, the skip link's target.
const MainID = "main"

// BibliographySectionOf is the id of the section that holds the bibliography in doc, or "".
func BibliographySectionOf(doc *paperdoc.Document) string {
	if doc == nil {
		return ""
	}
	entries := entryBlocks(doc)
	if len(entries) == 0 {
		return ""
	}
	parents := parentMap(doc.Nodes)
	section := ""
	for entry := range entries {
		around := enclosingSection(entry, doc.Nodes, parents)
		if around == "" || section != "" && around != section {
			return ""
		}
		section = around
	}
	owner := doc.Nodes[section]
	if owner == nil || len(owner.Children) == 0 {
		return ""
	}
	first := doc.Nodes[owner.Children[0]]
	if first == nil || first.Type != "heading" || !entriesLead(owner.Children[1:], doc.Nodes, entries) {
		return ""
	}
	return section
}

func parentMap(nodes map[string]*paperdoc.Node) map[string]string {
	parents := map[string]string{}
	for id, node := range nodes {
		if node == nil {
			continue
		}
		for _, child := range node.Children {
			parents[child] = id
		}
	}
	return parents
}

var floatBlocks = map[string]bool{"figure_float": true, "table_float": true}

// entriesLead: the children after the heading, floats aside, are the entries (or lists of them)
// and then only end matter, blocks that are no heading or section and hold no entry (addresses,
// running heads).
func entriesLead(children []string, nodes map[string]*paperdoc.Node, entries map[string]bool) bool {
	lead, rest := 0, false
	for _, name := range children {
		node := nodes[name]
		if node == nil {
			return false
		}
		switch {
		case floatBlocks[node.Type]:
		case !rest && onlyEntries(name, nodes, entries):
			lead++
		case node.Type == "heading" || node.Type == "section" || holdsEntry(name, nodes, entries):
			return false
		default:
			rest = true
		}
	}
	return lead > 0
}

// holdsEntry: the node is an entry block or holds one.
func holdsEntry(id string, nodes map[string]*paperdoc.Node, entries map[string]bool) bool {
	if entries[id] {
		return true
	}
	node := nodes[id]
	if node == nil {
		return false
	}
	for _, child := range node.Children {
		if holdsEntry(child, nodes, entries) {
			return true
		}
	}
	return false
}

// onlyEntries: the node is an entry block, or a list whose blocks all are.
func onlyEntries(id string, nodes map[string]*paperdoc.Node, entries map[string]bool) bool {
	if entries[id] {
		return true
	}
	node := nodes[id]
	if node == nil || !entryContainers[node.Type] {
		return false
	}
	for _, child := range node.Children {
		if !onlyEntries(child, nodes, entries) {
			return false
		}
	}
	return true
}

// entryBlocks are the blocks of the citations graph's bibliography entries.
func entryBlocks(doc *paperdoc.Document) map[string]bool {
	blocks := map[string]bool{}
	entries, _ := doc.Citations["entries"].([]any)
	for _, value := range entries {
		entry, _ := value.(map[string]any)
		list, _ := entry["blocks"].([]any)
		for _, block := range list {
			if id, ok := block.(string); ok {
				blocks[id] = true
			}
		}
	}
	return blocks
}

// enclosingSection is the nearest section node above id, or "".
func enclosingSection(id string, nodes map[string]*paperdoc.Node, parents map[string]string) string {
	for range 1000 {
		parent, ok := parents[id]
		if !ok {
			return ""
		}
		if node := nodes[parent]; node != nil && node.Type == "section" {
			return parent
		}
		id = parent
	}
	return ""
}

var entryContainers = map[string]bool{"unordered_list": true, "ordered_list": true, "description_list": true, "list_item": true}
