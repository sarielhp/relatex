package typstmath

import (
	"strings"

	"github.com/sarielhp/relatex/internal/mathexport"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// uprightArrows are the arrows that \big and its kin set higher than a letter, the ones of a commutative diagram.
const uprightArrows = "↓↑↕⇓⇑⇕"

// drawnSign writes a sign, an arrow or an equals sign that TeX draws at a length of its own with that length: \xrightarrow, the arrows of
// amscd and its @= (books/0001).
func drawnSign(sign *xmltree.Node) string {
	text := operator(sign.Content())
	if length := sign.Attrs[mathexport.DrawnLength]; length != "" {
		return "stretch(" + argument(text) + ", size: #" + formatPt(Length(length)) + "pt)"
	}
	printed := strtext.Strip(sign.Content())
	if printed == "" || !strings.Contains(uprightArrows, printed) || sign.Attrs[fenceHeight] == "" {
		return text
	}
	if height, tall := fenceSize(sign); tall {
		return "stretch(" + argument(text) + ", size: " + height + ")"
	}
	return text
}

// bigSign writes a sign that \big, \Big, \bigg or \Bigg sets at a size of its own, with that size: a row of the sign and a strut that holds
// the height (\Bigl(, f\Big|_0; books/0002). Typst has only a bracket around something tall grow, to the height of that.
func bigSign(row *xmltree.Node) (string, bool) {
	parts := row.Elements()
	if len(parts) < 2 || !fence(parts[0]) || parts[0].Attrs[fenceHeight] == "" || parts[1].Attrs["width"] != "0.000000pt" {
		return "", false
	}
	for _, part := range parts[1:] {
		if part.Name != "mspace" || Length(part.Attrs["width"]) != 0 {
			return "", false
		}
	}
	height, tall := fenceSize(parts[0])
	if !tall {
		return "", false
	}
	sign := operator(parts[0].Content())
	if strings.ContainsAny(sign, "([{}])") {
		sign = `\` + sign
	}
	sign = "stretch(" + sign + ", size: " + height + ")"
	if strings.ContainsAny(parts[0].Content(), "|‖∣∥") {
		return `class("normal", ` + sign + ")", true // no relation, whose space Typst would put around it
	}
	return sign, true
}
