package mathexport

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// wordFace gives the words of \text{if \textit{a} and \textbf{b}} the classes of the face TeX printed them in (decision 227).
// The page's style sheet draws them in the fonts of its running text. A letter of the mathematical alphabets has its style in
// itself and no text font has it: it keeps the font of the formula and gets no class.
func wordFace(node *Node) {
	face, ok := node.RawAttribute(mathml.PrintedFace)
	if !ok {
		return
	}
	node.RemoveAttribute(mathml.PrintedFace)
	parts := strings.Fields(face)
	if node.Name != "mtext" || len(parts) != 3 || mathml.HasAlphabetLetters(tokenString(node)) {
		return
	}
	classes := strings.Fields(node.Get("class"))
	for _, class := range mathml.FaceClasses(parts[0], parts[1], parts[2]) {
		if !slices.Contains(classes, class) {
			classes = append(classes, class)
		}
	}
	if len(classes) > 0 {
		node.SetAttribute("class", strings.Join(classes, " "))
	}
}
