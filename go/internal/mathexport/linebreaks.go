package mathexport

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// TeX breaks a formula in a sentence after a relation or a binary operator; a browser keeps it on one line, which the words before it
// leave half empty, and which goes over the edge of the page when the formula is long, the window narrow or the letters large. Chrome
// lays the row of a formula out as a line of text when the style sheet says so (LineBreakCSS): the pieces of the row stand as before,
// each a formula of its own to the browser, and a line may end after the marked signs. A reader still hears one formula.

const (
	// breaksClass is the class of the formula and of the rows down to the one that holds its pieces, breakClass that of a sign after
	// which a line may end.
	breaksClass = "breaks"
	breakClass  = "break"
	// wholeClass is the class of the row around a table among the pieces: as a piece itself the browser sets its rows one behind the other.
	wholeClass = "whole"
	// longFormula is the number of characters from which a formula may be broken.
	longFormula = 16
	// longGroup is the number of characters, about half a line, from which a group in brackets is broken, and a list at its commas.
	longGroup = 40
	// breakSpace is the least space, in thousandths of an em, before a relation or a binary operator.
	breakSpace = 200
)

// LineBreakCSS lets the pieces of a formula in running text stand on several lines, in a browser that lays out single pieces.
const LineBreakCSS = `@supports (display: inline math) {
  .breaks:not(.table-scroll *, .display_math *) { display: inline; white-space: nowrap; }
  .breaks:not(.table-scroll *, .display_math *) > :not(.breaks, annotation) { display: inline math; margin-inline: var(--before, 0) var(--after, 0); }
  .breaks:not(.table-scroll *, .display_math *) > mo.break { display: inline; white-space: normal; }
  .breaks:not(.table-scroll *, .display_math *) > mo.break::after { content: "\200B"; content: "\200B" / ""; }
  @media (min-width: 601px) { [data-wide]:not(.table-scroll *, .display_math *):has(> .breaks) { display: inline; overflow: visible; max-width: none; padding-block: 0; } }
}
`

// notBroken are the signs that no line ends after although they may have space before them.
const (
	notBroken      = "()[]{}|‖⟨⟩⌈⌉⌊⌋,;.!/"
	invisibleSigns = "\u2061\u2062\u2063\u2064"
)

// breakLines marks the pieces of a formula in running text. The browser gives a sign its space only inside a row of its own layout: the
// signs state theirs for the style sheet, which makes margins of them.
func breakLines(root *Node) {
	if root.Get("display") == "block" || formulaLength(root) < longFormula {
		return
	}
	chain, parts := breakableRow(root)
	if !breakRow(parts) {
		return
	}
	for _, row := range chain {
		row.SetAttribute("class", breaksClass)
	}
}

// linePiece is a part of a broken row: its margin, and whether a line may end after it, or after it when there is no better place.
type linePiece struct {
	node             *Node
	margin           string
	breakable, comma bool
	// opens and closes: a relation in two signs, ":=", has its space before the first and after the last.
	opens, closes bool
	// tight: an equals sign without space, the second one of ":=" when the space after it stands in the bracket that follows.
	tight bool
}

// breakRow marks the pieces of a row and tells whether a line may end in it. A long group in plain brackets is broken too.
func breakRow(parts []*Node) bool {
	pieces := make([]linePiece, len(parts))
	for index, part := range parts {
		found, known := signPiece(part)
		if !known {
			return false
		}
		inside := part.Name == "mo" && index > 0 && index < len(parts)-1 && part.Get("class") == ""
		found.breakable, found.comma, found.closes = found.breakable && inside, found.comma && inside, found.closes && inside
		pieces[index] = found
	}
	joinRelations(pieces)
	allowCommas(pieces)
	broken := false
	for _, piece := range pieces {
		if piece.breakable {
			piece.node.SetAttribute("class", breakClass)
			broken = true
		}
		if part := piece.node; part.Name == "mrow" && part.Get("class") == "" && formulaLength(part) > longGroup && breakRow(part.Elements()) {
			part.SetAttribute("class", breaksClass)
			broken = true
		}
	}
	if broken {
		for _, piece := range pieces {
			appendStyle(piece.node, piece.margin)
			if piece.node.Name == "mtable" {
				wrap(piece.node.Parent, piece.node, piece.node).SetAttribute("class", wholeClass)
			}
		}
	}
	return broken
}

// joinRelations keeps two relations in a row on one line, as TeX does: the line may end after the second (papers3/0853, ":="). A sign after
// a relation that has no space after it is the sign of a number, which stays with it ("< -0.98", papers/0069); so does each further sign of a
// run, "•••" (papers3/0670).
func joinRelations(pieces []linePiece) {
	for index := range len(pieces) - 1 {
		first, second := &pieces[index], &pieces[index+1]
		switch {
		case !first.opens:
		case second.opens:
			second.breakable = false
		case first.breakable && (second.closes || second.tight):
			first.breakable, second.breakable = false, second.closes
		}
	}
}

// allowCommas lets a line end after the commas of a stretch that has no relation or operator to end one at.
func allowCommas(pieces []linePiece) {
	start, length := 0, 0
	for index, piece := range pieces {
		length += formulaLength(piece.node)
		if !piece.breakable && index < len(pieces)-1 {
			continue
		}
		if length > longGroup {
			for at := start; at < index; at++ {
				pieces[at].breakable = pieces[at].breakable || pieces[at].comma
			}
		}
		start, length = index+1, 0
	}
}

// formulaLength is the number of characters a formula shows.
func formulaLength(root *Node) int {
	length := 0
	for _, node := range append([]*Node{root}, root.Descendants()...) {
		switch node.Name {
		case "mi", "mo", "mn", "mtext":
			length += utf8.RuneCountInString(strings.TrimSpace(tokenString(node)))
		}
	}
	return length
}

// breakableRow are the rows that hold nothing but the next one, from the formula down, and the pieces of the last of them. The pieces of a
// row in display style keep that style, which they inherit from it, and TeX breaks such a formula too (books/0004).
func breakableRow(root *Node) (chain, parts []*Node) {
	for row := root; ; row = parts[0] {
		if row.Get("class") != "" {
			return nil, nil
		}
		chain, parts = append(chain, row), nil
		for _, child := range row.Elements() {
			if child.Name != "annotation" {
				parts = append(parts, child)
			}
		}
		if len(parts) != 1 || !slices.Contains([]string{"mrow", "semantics", "mstyle"}, parts[0].Name) {
			return chain, parts
		}
	}
}

// signPiece is a piece with the margin it needs when it is a sign, or a sign with something over or under it, and whether that is a
// relation or a binary operator, or a comma. A sign that grows with its row, or whose space the formula does not say, is not known.
func signPiece(part *Node) (found linePiece, known bool) {
	found.node = part
	sign := part
	for (slices.Contains(scripted, sign.Name) || sign.Name == "mrow" && len(sign.Elements()) == 1) && len(sign.Elements()) > 0 {
		sign = sign.Elements()[0]
	}
	if sign.Name != "mo" {
		return found, true
	}
	text := strings.TrimSpace(tokenString(sign))
	if strings.Contains(invisibleSigns, text) {
		return found, true
	}
	if sign.Get("stretchy") == "true" || sign.Get("fence") == "true" || strings.Contains(sign.Get("style")+part.Get("style"), "margin") {
		return found, false
	}
	before, first := signSpace(sign, "lspace")
	after, second := signSpace(sign, "rspace")
	if before != 0 || after != 0 {
		found.margin = "--before:" + emText(before) + ";--after:" + emText(after)
	}
	found.breakable, found.comma = before >= breakSpace && !strings.Contains(notBroken, text), text == ","
	found.opens = found.breakable && after == 0
	found.closes = before == 0 && after >= breakSpace && !strings.Contains(notBroken, text)
	found.tight = before == 0 && after == 0 && text == "="
	return found, first && second
}

// signSpace is the space a sign states at one side, in thousandths of an em.
func signSpace(sign *Node, side string) (int, bool) {
	stated := sign.Get(side)
	if stated == "0" {
		return 0, true
	}
	number, unit := strings.CutSuffix(stated, "em")
	share, err := strconv.ParseFloat(number, 64)
	return int(math.Round(share * 1000)), unit && err == nil
}
