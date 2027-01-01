package contrast

import "github.com/sarielhp/relatex/internal/paperdoc"

// blockInks are the inks of text inside a beamer block (decision 083, amendment 1). A block paints
// its title and body boxes behind its text, as a table cell may: white on a block's coloured title
// reads in the PDF, so it is no ink the author hid.
func blockInks(doc *paperdoc.Document) map[string]bool {
	found := map[string]bool{}
	if doc == nil {
		return found
	}
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		node, ok := doc.Nodes[id]
		if !ok || node == nil || depth > 64 {
			return
		}
		for _, span := range deepSpans(node.Content) {
			for _, color := range spanInks(doc, span) {
				found[color] = true
			}
		}
		for _, child := range node.Children {
			walk(child, depth+1)
		}
	}
	for id, node := range doc.Nodes {
		if node != nil && node.Type == "theorem" && node.Semantics != nil && node.Semantics.BeamerBlock != nil {
			walk(id, 0)
		}
	}
	return found
}
