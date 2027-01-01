package mathexport

import (
	_ "embed"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// The script capitals that TeX set in a roundhand font (mathml.RoundhandClass) are drawn in a font of their own, linked beside the page
// (tools/build_script_font); the font of the page's formulas has the calligraphic shapes only.

// RoundhandFamily is the name of that font.
const RoundhandFamily = "L2D Math Script"

// RoundhandFile is its file in fonts/ beside the page.
const RoundhandFile = "math-script.otf"

// RoundhandCSS draws the roundhand letters. An accent over one stands to the right of its middle, as the letter leans: by 0.28 em, the middle
// of rsfs's kerns with its skewchar, of which the accent's font has a little (papers4/1034).
const RoundhandCSS = "math ." + mathml.RoundhandClass + "{font-family:'" + RoundhandFamily + "'," + MathFontFamily + "}" +
	"mover[accent='true']>." + mathml.RoundhandClass + "+mo{position:relative;left:.25em}"

// RoundhandUsed is whether a formula of the document has roundhand letters.
func RoundhandUsed(document map[string]any) bool {
	nodes, _ := document["nodes"].(map[string]any)
	for _, value := range nodes {
		node, _ := value.(map[string]any)
		if source, ok := node["mathml"].(string); ok && node["type"] == "math" && mathml.HasRoundhand(source) {
			return true
		}
	}
	return false
}

// roundhandTucks are how far a subscript moves under a roundhand capital that leans, in thousandths of an em
// (tools/build_script_font).
//
//go:embed roundhand_tucks.txt
var roundhandTucks string

var tucks = readCorrections(roundhandTucks)

// calligraphicTucks are the same for the calligraphic capitals of the page's math font, whose boxes reach to the end of their arms too: TeX's
// letter stands out of its box by its italic correction (cmsy10; papers3/0843).
//
//go:embed calligraphic_tucks.txt
var calligraphicTucks string

var calligraphic = readCorrections(calligraphicTucks)

// tuckOf is how far the subscript of a letter moves under it.
func tuckOf(letter *Node) int {
	if slices.Contains(strings.Fields(letter.Get("class")), mathml.RoundhandClass) {
		return tucks[tokenString(letter)]
	}
	return calligraphic[tokenString(letter)]
}

// tuckSubscripts sets the subscript of every script capital, one accent or more over it or none, as near as TeX does: the box of the
// letter reaches to the end of its upper loop.
func tuckSubscripts(root *Node) {
	for _, letter := range root.Descendants() {
		tuck := tuckOf(letter)
		if tuck == 0 {
			continue
		}
		base := letter
		for base.Parent != nil && base.Parent.Name == "mover" && base.Parent.Get("accent") == "true" && base.Parent.Elements()[0] == base {
			base = base.Parent
		}
		if base.Parent == nil || base.Parent.Name != "msub" && base.Parent.Name != "msubsup" {
			continue
		}
		if parts := base.Parent.Elements(); parts[0] == base {
			appendStyle(parts[1], "margin-left:-"+emText(tuck*1000/scriptShare))
		}
	}
}
