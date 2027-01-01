package contrast

import "github.com/sarielhp/relatex/internal/paperdoc"

// PanelGrounds are the grounds of the boxes the blocks are printed in (paperdoc.Panel), for each node in one: the ground of the box, or the
// title's own.
func PanelGrounds(doc *paperdoc.Document) map[string]string {
	grounds := map[string]string{}
	if doc == nil {
		return grounds
	}
	var give func(id, fill string, depth int)
	give = func(id, fill string, depth int) {
		node := doc.Nodes[id]
		if node == nil || depth > 64 {
			return
		}
		grounds[id] = fill
		for _, child := range node.Children {
			give(child, fill, depth+1)
		}
	}
	for id, node := range doc.Nodes {
		if node != nil && node.Panel != nil && node.Panel.Fill != "" {
			give(id, node.Panel.Fill, 0)
		}
	}
	return grounds
}
