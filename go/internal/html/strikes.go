package html

import (
	"strings"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// formulaCSS draws the parts of formulas that need a style sheet, for a document that has any: the strokes of \cancel, words in
// bold or in another font, roundhand letters, the rows of arrays, and marks over or under a part.
func formulaCSS(doc *paperdoc.Document) string {
	if doc == nil {
		return ""
	}
	strikes, words, arrays, marks, roundhand := "", "", "", "", ""
	for _, node := range doc.Nodes {
		if node == nil || node.MathML == nil {
			continue
		}
		if strings.Contains(*node.MathML, "<"+mathml.StrikeElement) {
			strikes = mathml.StrikeCSS
		}
		if mathml.HasStyledWords(*node.MathML) || strings.Contains(*node.MathML, mathml.PrintedFace) {
			words = mathml.LetterStyleCSS
		}
		if mathml.HasRoundhand(*node.MathML) {
			roundhand = mathexport.RoundhandCSS
		}
		if strings.Contains(*node.MathML, "<mtable") {
			arrays = mathexport.ArrayRowCSS
		}
		if strings.Contains(*node.MathML, "<mover") || strings.Contains(*node.MathML, "<munder") || strings.ContainsAny(*node.MathML, "⏟⏞") {
			marks = mathexport.MarkCSS
		}
	}
	return words + strikes + arrays + marks + roundhand
}
