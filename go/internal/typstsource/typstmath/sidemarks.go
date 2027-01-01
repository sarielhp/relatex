package typstmath

import (
	"slices"
	"strings"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// overUnder are the signs whose marks Typst sets over and under them, first and last of each run: the relations and
// arrows everywhere, the large operators in a display. TestOverUnderSigns asks Typst for them.
var overUnder = [][2]rune{
	{0x003A, 0x003A}, {0x003C, 0x003E}, {0x2190, 0x21B3}, {0x21B6, 0x21B7}, {0x21BA, 0x21FF}, {0x2208, 0x220D},
	{0x220F, 0x2211}, {0x221A, 0x221D}, {0x2223, 0x2226}, {0x2234, 0x2237}, {0x2239, 0x223D}, {0x2241, 0x228B},
	{0x228F, 0x2292}, {0x22A2, 0x22A3}, {0x22A6, 0x22B8}, {0x22C0, 0x22C3}, {0x22C8, 0x22C8}, {0x22CD, 0x22CD},
	{0x22D0, 0x22D1}, {0x22D4, 0x22ED}, {0x22F2, 0x22FF}, {0x27C2, 0x27C4}, {0x27C8, 0x27CD}, {0x27D2, 0x27DF},
	{0x27F0, 0x27FF}, {0x2900, 0x297F}, {0x29CE, 0x29D5}, {0x29DF, 0x29DF}, {0x29E1, 0x29E1}, {0x29E3, 0x29E6},
	{0x29F4, 0x29F4}, {0x29F8, 0x29F9}, {0x2A00, 0x2A0A}, {0x2A1D, 0x2A21}, {0x2A59, 0x2A59}, {0x2A66, 0x2A70},
	{0x2A73, 0x2AE0}, {0x2AE2, 0x2AF0}, {0x2AF2, 0x2AF3}, {0x2AF7, 0x2AFA}, {0x2AFC, 0x2AFC}, {0x2AFF, 0x2AFF},
}

// besideBase writes the base of marks that stand beside it. TeX sets the marks of a relation at its right ("=_A", a
// path in a type, 420 times in books/0007), Typst over and under it unless told: scripts(=).
func (m *MathWriter) besideBase(base *xmltree.Node) (text string, told bool) {
	text = m.node(base)
	if strings.HasPrefix(text, `class("relation", `) {
		return "scripts(" + text + ")", true
	}
	sign := strtext.Strip(base.Content())
	runes := []rune(sign)
	if len(runes) != 1 || unwrapSole(base).Name != "mo" || (m.size != displaySize && slices.Contains(large, sign)) {
		return text, false
	}
	if !stacksMarks(sign) {
		return text, false
	}
	return "scripts(" + argument(text) + ")", true
}

// stacksMarks: Typst sets the marks of a sign over and under it.
func stacksMarks(sign string) bool {
	runes := []rune(sign)
	return len(runes) == 1 && slices.ContainsFunc(overUnder, func(run [2]rune) bool { return run[0] <= runes[0] && runes[0] <= run[1] })
}
