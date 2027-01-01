package paperdoc

// validateClose: only a paragraph stands close, behind a paragraph of the same parent.
func validateClose(doc *Document, id string) {
	node := doc.Nodes[id]
	if node == nil {
		return
	}
	if node.Close && node.Type != "paragraph" {
		fail("Only a paragraph stands close to another")
	}
	for index, child := range node.Children {
		if own := doc.Nodes[child]; own != nil && own.Close && !paragraphBefore(doc, node.Children[:index]) {
			fail("A close paragraph stands behind no paragraph")
		}
	}
}

func paragraphBefore(doc *Document, siblings []string) bool {
	last := len(siblings) - 1
	return last >= 0 && doc.Nodes[siblings[last]] != nil && doc.Nodes[siblings[last]].Type == "paragraph"
}
