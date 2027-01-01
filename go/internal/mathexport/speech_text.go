package mathexport

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/mathml"
)

// The collector ends a word of \text at a font kern: TeX's font shaping writes the kerning (and
// ligature) break as a discretionary that prints nothing, so \text{otherwise} reaches the page as
// two placed pieces, "other" and "wise", and a speech engine reads "other wise" (sample 81). A
// word space is a space character inside one piece and an explicit \kern is a space or nothing
// inside one piece, but \ , \quad, \hfill and a line's glue leave two pieces with no space
// character either, only a gap. Joining pieces across a gap would glue words ("by(3.24)"), so only
// a gap that is a kern joins. Joining changes no glyph and no space: MathML draws the text pieces
// of a row side by side where their placements put them.

// A piece's offset (lspace) is its x position in the box, not the gap before it, and its width is
// not written, so the gap between two pieces is the offset step less the left piece's advance.
// That advance is estimated from the letters (glyphEm) at the largest text size (textSizeBound,
// pt). A font kern is under kernBound of an em: the 0.08 em letter-kern bound of the word-spacing
// check (lib/relatex/draw7_word_check.rb), widened to 0.1 for the estimate's error; a word space
// is a quarter em and \quad a whole one.
const (
	textSizeBound = 12.0
	kernBound     = 0.1
)

// joinTextRuns joins the placed text pieces of one box that a font kern split.
func joinTextRuns(row *Node) {
	if row.Name != "mrow" || row.Parent == nil || row.Parent.Name != "mpadded" {
		return
	}
	if verticalDots(row) {
		return
	}
	kept := []*Node{}
	var previous textPiece
	for _, child := range row.Elements() {
		piece, ok := placedText(child)
		if ok && previous.text != nil && kernBetween(previous, piece) {
			previous.text.join(piece.text)
			previous.takeSpace(piece)
			continue
		}
		kept = append(kept, child)
		previous = piece
	}
	row.setElements(kept)
}

// takeSpace gives a joined text the space after its last piece.
func (p *textPiece) takeSpace(last textPiece) {
	if !last.spaced {
		return
	}
	p.spaced = true
	if own := last.text.Parent; own.Has(printedSpace) {
		p.text.Parent.SetAttribute(printedSpace, own.Get(printedSpace))
		return
	}
	if _, space, found := strings.Cut(last.text.Get("style"), spaceStyle); found {
		appendStyle(p.text, spaceStyle+space)
	}
}

// kernBetween reports whether two pieces sit one against the other as a font kern leaves them: no
// space at the edges, one face, no bracket against a word (a bracket is never kerned into a word without a
// space: "by" and "(3.24)"), one line, and an offset step no wider than the left piece's advance and a kern.
func kernBetween(previous, piece textPiece) bool {
	left, right := tokenString(previous.text), tokenString(piece.text)
	if previous.spaced || previous.text.Get("class") != piece.text.Get("class") || !near(previous.y, piece.y) || edgeSpace(left, false) || edgeSpace(right, true) || bracketEdge(left, right) {
		return false
	}
	if slices.Contains(strings.Fields(previous.text.Get("class")), mathml.SmallCapsClass) {
		left = strings.ToUpper(left) // Small capitals are as wide as capitals: 0.59 em where a small letter has 0.49.
	}
	return piece.x-previous.x <= (glyphEm(left)+kernBound)*textSizeBound
}

// bracketEdge reports an opening bracket after, or a closing bracket before, a letter or digit.
func bracketEdge(left, right string) bool {
	leftRunes, rightRunes := []rune(left), []rune(right)
	last, first := leftRunes[len(leftRunes)-1], rightRunes[0]
	return wordRune(last) && strings.ContainsRune("([{", first) || strings.ContainsRune(")]}", last) && wordRune(first)
}

func wordRune(character rune) bool { return unicode.IsLetter(character) || unicode.IsDigit(character) }

// glyphEm estimates the advance of text in em from the class of each character.
func glyphEm(text string) float64 {
	total := 0.0
	for _, character := range text {
		switch {
		case strings.ContainsRune("ijlI.,;:'!|", character):
			total += 0.26
		case strings.ContainsRune("ftr()[]- ", character):
			total += 0.36
		case strings.ContainsRune("mMwW", character):
			total += 0.85
		case unicode.IsUpper(character):
			total += 0.64
		case unicode.IsDigit(character):
			total += 0.56
		default:
			total += 0.54
		}
	}
	return total
}

// textPiece is a text piece of a box and where it begins, in points from the box's left end and baseline.
type textPiece struct {
	text *Node
	x, y float64
	// spaced is whether print has a space after it (wordRoom).
	spaced bool
}

// placedText is a text piece the collector pinned in its box: an mpadded of zero size with a
// length offset holding one mtext, as its placed() writes every piece of a \text box.
func placedText(piece *Node) (textPiece, bool) {
	if !pinnedPiece(piece) {
		return textPiece{}, false
	}
	offset, _ := pointValue(piece, "lspace")
	inner := piece.Elements()
	if len(inner) != 1 || inner[0].Name != "mtext" || len(inner[0].Elements()) != 0 {
		return textPiece{}, false
	}
	height, _ := pointValue(piece, "voffset")
	return textPiece{inner[0], offset, height, piece.Has(printedSpace) || strings.Contains(inner[0].Get("style"), spaceStyle)}, true
}

// edgeSpace reports whether text begins (first) or ends with a space, or is empty: a word
// boundary a kern never stands at.
func edgeSpace(text string, first bool) bool {
	if text == "" {
		return true
	}
	runes := []rune(text)
	character := runes[0]
	if !first {
		character = runes[len(runes)-1]
	}
	return unicode.IsSpace(character)
}

// pinnedPiece reports whether a node is a box without a size at a place of its own.
func pinnedPiece(piece *Node) bool {
	if piece.Name != "mpadded" {
		return false
	}
	for _, name := range []string{"width", "height", "depth"} {
		if value, ok := pointValue(piece, name); !ok || value != 0 {
			return false
		}
	}
	_, ok := pointValue(piece, "lspace")
	return ok
}
