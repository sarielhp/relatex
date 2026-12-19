package mathexport

import "strings"

// CellReference identifies the printed words of a cell link and the surrounding
// MathML text that names it. The link is a sibling of the formula in HTML and EPUB.
type CellReference struct {
	Box, Text, Target string
}

// CellReferences leaves the formula intact. Only one exact box and one exact
// occurrence in it identify a reference unambiguously.
func CellReferences(root *Node, content []any) []CellReference {
	var links []CellReference
	for _, value := range content {
		ref, _ := value.(map[string]any)
		box, ok := ref["mtext"].(string)
		if !ok {
			continue
		}
		text, _ := ref["text"].(string)
		target, _ := ref["target"].(string)
		if text != "" && target != "" && strings.Count(box, text) == 1 && uniqueBox(root, box) {
			links = append(links, CellReference{Box: box, Text: text, Target: target})
		}
	}
	return links
}

func uniqueBox(root *Node, box string) bool {
	found := false
	for _, n := range root.Descendants() {
		if n.Name != "mtext" || len(n.Children) != 1 || !n.Children[0].Text || n.Children[0].Value() != box {
			continue
		}
		if found {
			return false
		}
		found = true
	}
	return found
}
