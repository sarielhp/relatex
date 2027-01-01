package mathexport

import (
	"strings"
	"unicode/utf8"
)

// operatorLetters writes a large operator that the formula records as a letter as the operator it is: an \int alone in the cell of an
// alignment (papers6/0836). A browser takes the large sign of a display for an operator only. The space around it and the place of its
// limits stay as recorded.
func operatorLetters(root *Node) {
	for _, node := range root.Descendants() {
		text := strings.TrimSpace(tokenString(node))
		if node.Name != "mi" || utf8.RuneCountInString(text) != 1 || !strings.Contains(largeOperators, text) {
			continue
		}
		node.Name = "mo"
		node.RemoveAttribute("mathvariant")
		node.SetAttribute("lspace", "0")
		node.SetAttribute("movablelimits", "false")
		node.SetAttribute("rspace", "0")
	}
}
