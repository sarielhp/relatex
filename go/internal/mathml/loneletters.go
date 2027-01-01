package mathml

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathtokens"
)

// A lone letter or digit in a style of its own is a symbol where it stands alone in its box ($\textbf{x}$): it is written in
// the mathematical alphabet, so a reader hears "bold x", as for \mathbf{x}. Among the words of a \text it is text as they are
// (\text{\textbf{3} apples}, \text{\textbf{R}ead}): the plain letter stays, and a class sets it (decision 227). So it does in a
// face no alphabet has.

// HasAlphabetLetters is whether a text has a letter of the mathematical alphabets. A text font has none of them.
func HasAlphabetLetters(text string) bool {
	return strings.ContainsFunc(text, func(character rune) bool {
		_, _, styled := mathtokens.DecodeAlphabet(character)
		return styled
	})
}

// letterWords are the text elements with one letter that are text: those beside a word in their box, and those in a
// face no alphabet has.
func letterWords(root *Node) map[*Node]bool {
	words := map[*Node]bool{}
	var visit func(node *Node)
	visit = func(node *Node) {
		single, beside := []*Node{}, false
		for _, child := range node.Elements() {
			token := placedText(child)
			if token == nil {
				continue
			}
			if len(readLetters(token.string(), LetterStyle{})) > 1 {
				beside = true
				continue
			}
			single = append(single, token)
		}
		for _, token := range single {
			words[token] = words[token] || beside || noAlphabet(token)
		}
		for _, child := range node.Elements() {
			visit(child)
		}
	}
	visit(root)
	return words
}

// placedText is the text a placed piece of a box holds; nil for any other element, a box of its own among them.
func placedText(piece *Node) *Node {
	children := piece.Elements()
	if piece.Name != "mpadded" || piece.Attr("voffset") == "" || len(children) != 1 || children[0].Name != "mtext" {
		return nil
	}
	return children[0]
}

// noAlphabet is whether TeX printed a token in small capitals or in a bold or slanted typewriter font: no alphabet shows them.
func noAlphabet(token *Node) bool {
	face := strings.Fields(token.Attr(PrintedFace))
	if len(face) != 3 {
		return false
	}
	bold, slanted := strings.Contains(face[1], "b"), slices.Contains(italicShapes, face[2])
	return slices.Contains(smallCapsShapes, face[2]) || face[0] == "monospace" && (bold || slanted)
}
