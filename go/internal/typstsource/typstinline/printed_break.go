package typstinline

import (
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// Typst does not break an inline formula between delimiters. Where the PDF broke one there after a
// comma (an author's \linebreak in a long set, papers6/0519), the formula is written as two, so
// that Typst may break at the same comma instead of running off the line.

const (
	commaMark = " , "
	// lineBack and lineDown are how far (bp) the next glyph steps left and down at a new line; a
	// script or a stacked fraction steps less far left.
	lineBack = 72.0
	lineDown = 6.0
)

// brokenAsPrinted is the Typst inline formula of body, split at the printed line breaks.
func brokenAsPrinted(glyphs []pagesetup.Glyph, body string) string {
	breaks := printedCommaBreaks(glyphs)
	if len(breaks) == 0 {
		return "$" + body + "$"
	}
	var out strings.Builder
	out.WriteString("$")
	seen, from := 0, 0
	for _, at := range commaPositions(body) {
		seen++
		if breaks[seen] && insideBraces(body[:at]) {
			out.WriteString(body[from:at] + " ,$ $")
			from = at + len(commaMark)
		}
	}
	out.WriteString(body[from:] + "$")
	return out.String()
}

// printedCommaBreaks holds k when the formula's k-th printed comma ends a printed line.
func printedCommaBreaks(glyphs []pagesetup.Glyph) map[int]bool {
	breaks := map[int]bool{}
	commas := 0
	for index, glyph := range glyphs {
		if glyph.Text != "," {
			continue
		}
		commas++
		if index+1 < len(glyphs) {
			next := glyphs[index+1]
			if next.Page == glyph.Page && glyph.X-next.X > lineBack && next.Y-glyph.Y > lineDown {
				breaks[commas] = true
			}
		}
	}
	return breaks
}

// commaPositions is where each literal comma of the formula body stands, strings left out.
func commaPositions(body string) []int {
	positions := []int{}
	quoted := false
	for index := 0; index < len(body); index++ {
		switch {
		case body[index] == '\\':
			index++
		case body[index] == '"':
			quoted = !quoted
		case !quoted && strings.HasPrefix(body[index:], commaMark):
			positions = append(positions, index)
		}
	}
	return positions
}

// insideBraces reports whether head ends between a brace and its partner, outside parentheses.
func insideBraces(head string) bool {
	braces, parentheses := 0, 0
	quoted := false
	for index := 0; index < len(head); index++ {
		switch char := head[index]; {
		case char == '\\':
			index++
		case char == '"':
			quoted = !quoted
		case quoted:
		case char == '{':
			braces++
		case char == '}':
			braces--
		case char == '(':
			parentheses++
		case char == ')':
			parentheses--
		}
	}
	return braces > 0 && parentheses == 0
}
