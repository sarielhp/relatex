package pdftag

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathexport"
)

// equationNumberLeaf is the leaf a numbered display's number takes when the owners give its glyphs to
// the display itself: the display's last formula, which TeX sets beside the number. The display is no
// leaf (the model's tree holds only its formulas) and the number is no text of the model, so the
// owners left the glyphs open and the alignment bound "(13)" to the next paragraph's own "(13)"
// reference, which read back before the paragraph's first word (papers4 0943, 0966, papers5 1350). ""
// when node is no display or holds no formula leaf.
func (b *builder) equationNumberLeaf(node string) string {
	n, ok := b.doc.Nodes[node]
	if !ok || n.Type != "display_math" {
		return ""
	}
	for _, item := range slices.Backward(n.Content) {
		if item.Type == "math" {
			if _, isLeaf := b.leaves[item.Node]; isLeaf {
				return item.Node
			}
		}
	}
	return ""
}

// displayNumber is the equation number a display's content sets beside its formulas, and the place of the formula that
// holds its glyphs (equationNumberLeaf), the last one.
func displayNumber(items []contentItem) (number string, last int) {
	var text strings.Builder
	last = -1
	for index, item := range items {
		switch item.Type {
		case "text", "reference": // \tag{by \ref{a}} (books/0004)
			text.WriteString(item.Text)
		case "math":
			last = index
		}
	}
	return strings.TrimSpace(text.String()), last
}

// numberFormula gives a formula the number printed beside it, in its text and its MathML, as an alignment's rows have
// theirs: the number is inside the Formula, whose alternatives are all a reader gets of it.
func (b *builder) numberFormula(element *selem, number string) {
	source := mathexport.Numbered(b.doc.Nodes[element.leaf].MathML, number)
	element.alt, element.mathml = formulaAlt(source), mathexport.Embedded(source)
}
