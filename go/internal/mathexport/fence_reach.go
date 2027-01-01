package mathexport

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/mathml"
)

// How far the content of a \left...\right pair reaches over and under the line, in em of the formula, by TeX's rules for scripts
// (Appendix G of the TeXbook, with the parameters of Computer Modern). TeX then takes the first size of the delimiter that
// covers nine tenths of it: a pair around e^{\alpha(x - V_T^{\Phi_0})} is printed 2.4 em tall (papers4/0957), and the pairs of
// ((w-(X^--H^-)_+)_+-H^-)_+ from the inner one 1.2, 1.8 and 2.4 em (papers6/0658).

const (
	mathAxis = 0.25
	// supRaise, subLower and pairLower are how far TeX moves a superscript, a subscript, and one under a superscript.
	// TeX raises a superscript less in a subscript.
	supRaise, crampedRaise, subLower, pairLower = 0.41, 0.29, 0.15, 0.25
	// supDrop is how far under the top of its base a superscript may begin, subDrop how far under its bottom a subscript is, where the
	// base is no single character.
	supDrop, subDrop = 0.247, 0.05
	// supClear is the least height of the bottom of a superscript, subClear the greatest of the top of a subscript.
	supClear, subClear = 0.11, 0.344
	scriptScale        = 0.7
	smallestScale      = 0.5
	delimiterShare     = 0.901
	delimiterShortfall = 0.5
)

// delimiterSizes are the heights, in em, of the sizes of a delimiter: the plain one of a script in a script, of a script and of
// the line, then \big, \Big, \bigg and \Bigg.
var delimiterSizes = [...]float64{smallestScale, scriptScale, 1, 1.2, 1.8, 2.4, 3}

// mathStyle is the scale of a part of a formula, and whether TeX sets it cramped, as in a subscript.
type mathStyle struct {
	scale   float64
	cramped bool
}

const (
	lowLetters   = "acegmnopqrsuvwxyzαγεηικμνοπρςστυφχψωϵϕϱϖ⋅,.:;=<>∼≈→"
	crosses      = "+−±∓"
	descenders   = "gjpqy,;()[]{}|‖/βγζημξρφϕχψς"
	lowHeight    = 0.45
	crossHeight  = 0.583
	crossDepth   = 0.083
	digitHeight  = 0.65
	tokenHeight  = 0.69
	tokenDepth   = 0.2
	softestFence = 1.2
)

type mathExtent struct{ up, down float64 }

func (e mathExtent) with(other mathExtent) mathExtent {
	return mathExtent{math.Max(e.up, other.up), math.Max(e.down, other.down)}
}

// delimiter is the height TeX sets a delimiter around this extent in, in a part of this scale.
func (e mathExtent) delimiter(scale float64) float64 {
	reach := 2 * math.Max(e.up-float64(mathAxis*scale), e.down+float64(mathAxis*scale))
	need := math.Max(delimiterShare*reach, reach-delimiterShortfall)
	for _, size := range delimiterSizes {
		if size >= scale && size >= need {
			return size
		}
	}
	return need
}

// script is the style of a superscript of a part of this style, or of its subscript.
func (style mathStyle) script(sub bool) mathStyle {
	smaller := mathStyle{scale: smallestScale, cramped: style.cramped || sub}
	if style.scale == 1 {
		smaller.scale = scriptScale
	}
	return smaller
}

// extentOf is the extent of nodes in a row.
func extentOf(nodes []*Node, style mathStyle) mathExtent {
	var whole mathExtent
	for _, node := range nodes {
		whole = whole.with(nodeExtent(node, style))
	}
	return whole
}

func nodeExtent(node *Node, style mathStyle) mathExtent {
	children := node.Elements()
	switch node.Name {
	case "mi", "mn", "mo", "mtext":
		return tokenExtent(node, style.scale)
	case "msub", "msup", "msubsup":
		if len(children) > 1 {
			return scriptExtent(node.Name, children, style)
		}
	case "mrow":
		if len(children) > 1 && texFence(children[0]) && texFence(children[len(children)-1]) {
			inner := extentOf(children[1:len(children)-1], style)
			half, axis := float64(inner.delimiter(style.scale)/2), float64(mathAxis*style.scale)
			return inner.with(mathExtent{half + axis, half - axis})
		}
	}
	return extentOf(children, style)
}

func tokenExtent(node *Node, scale float64) mathExtent {
	text, _ := node.TextValue()
	text = mathml.PlainLetters(text)
	if strings.TrimSpace(text) == "" {
		return mathExtent{}
	}
	if plain := strings.TrimSpace(text); strings.Trim(plain, crosses) == "" {
		return mathExtent{up: crossHeight * scale, down: crossDepth * scale}
	}
	extent := mathExtent{up: lowHeight * scale}
	if strings.ContainsFunc(text, func(sign rune) bool { return !strings.ContainsRune(lowLetters, sign) && !unicode.IsDigit(sign) }) {
		extent.up = tokenHeight * scale
	} else if strings.ContainsFunc(text, unicode.IsDigit) {
		extent.up = digitHeight * scale
	}
	if strings.ContainsAny(text, descenders) {
		extent.down = tokenDepth * scale
	}
	return extent
}

// character is whether a base is one character for TeX: a sign, a letter, or a number, of which the last digit carries the scripts.
func character(node *Node) bool {
	text, _ := node.TextValue()
	return node.Name == "mn" || (node.Name == "mi" || node.Name == "mo") && utf8.RuneCountInString(strings.TrimSpace(text)) == 1
}

func scriptExtent(name string, children []*Node, style mathStyle) mathExtent {
	base, scale := nodeExtent(children[0], style), style.scale
	whole := base
	top, bottom := base.up-float64(supDrop*scale), base.down+float64(subDrop*scale)
	if character(children[0]) {
		top, bottom = 0, 0
	}
	if name != "msub" {
		script, least := nodeExtent(children[len(children)-1], style.script(false)), supRaise
		if style.cramped {
			least = crampedRaise
		}
		raise := max(least*scale, top, script.down+float64(supClear*scale))
		whole = whole.with(mathExtent{up: raise + script.up})
	}
	if name != "msup" {
		script, least := nodeExtent(children[1], style.script(true)), subLower
		if name == "msubsup" {
			least = pairLower
		}
		lower := max(least*scale, bottom, script.up-float64(subClear*scale))
		whole = whole.with(mathExtent{down: lower + script.down})
	}
	return whole
}
