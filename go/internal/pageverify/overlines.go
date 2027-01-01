package pageverify

import (
	"math"
	"slices"
	"strings"
)

// A line over signs alone, as \overline and a root have it (overlines.rb): it covers the same signs as in print,
// and leaves room above them. The rule of lines pairs the lines; here is what a paired one looks like.

const (
	// The middle of a sign is under a line, or not, when it is so by this much, in em: more than two pixels.
	clearOfLine = 0.15
	// A sign is under a printed line when its middle is by this much within its ends: that of \bar ends beside
	// the script of its letter.
	withinLine = 0.05
	// TeX leaves three thicknesses of the line above the signs, 0.12 em; a line within lineClose of them, a
	// half a pixel, touches them. A line further above them than roomMost is a side of a frame.
	lineRoom  = 0.08
	roomMost  = 0.3
	lineClose = 0.03
)

// overlineFinding takes the line and the places of the signs beside it on both sides.
func overlineFinding(inPrint, page ownLine, pairs []pair) (fault, bool) {
	under := func(signs besides) bool {
		return len(signs) > 0 && !slices.ContainsFunc(signs, func(sign int) bool { return sign%2 == 0 })
	}
	if !inPrint.line.across() || !under(inPrint.beside) || !under(page.beside) {
		return fault{}, false
	}
	if wrong, ok := shorterLine(inPrint, page.line, pairs); ok {
		return wrong, true
	}
	return touchingLine(inPrint, page, pairs)
}

func shorterLine(inPrint ownLine, shown Line, pairs []pair) (fault, bool) {
	var signs, bare []pair
	for _, index := range inPrint.beside {
		own := pairs[index/2]
		if centre := own[0].centre(); centre >= inPrint.line.Left+withinLine && centre <= inPrint.line.Right-withinLine {
			signs = append(signs, own)
		}
	}
	for _, own := range signs {
		if drawn := own[1]; drawn.Row == shown.Row && (drawn.centre() < shown.Left-clearOfLine || drawn.centre() > shown.Right+clearOfLine) {
			bare = append(bare, own)
		}
	}
	if len(bare) == 0 || len(bare) == len(signs) {
		return fault{}, false
	}
	return fault{kind: "line", text: "a line is printed over «" + spelledPairs(signs) + "», on the page not over «" + spelledPairs(bare) + "» of them"}, true
}

// touchingLine measures the room under a line over the letters it is printed over, on both sides: a prime after them reaches higher
// than the line and may stand beside it on the page (papers5/1324).
func touchingLine(inPrint, page ownLine, pairs []pair) (fault, bool) {
	room := func(line Line, side int) float64 {
		least := math.Inf(1)
		for _, index := range inPrint.beside {
			least = min(least, pairs[index/2][side].Top-line.Bottom)
		}
		return least
	}
	own, shown := room(inPrint.line, 0), room(page.line, 1)
	if own < lineRoom || own > roomMost || shown > lineClose {
		return fault{}, false
	}
	return fault{kind: "line", text: "a line is printed " + number(round(own, 2)) + " em above «" + lineText(inPrint.beside, pairs) +
		"», on the page " + atLeastZero(shown) + " em"}, true
}

func spelledPairs(signs []pair) string {
	var text strings.Builder
	for _, own := range signs {
		text.WriteString(own[0].Char)
	}
	return text.String()
}
