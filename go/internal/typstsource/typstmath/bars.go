package typstmath

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// The bars of a norm or an absolute value, ‖f‖ and |x|. Typst prints a blank of the source beside a bar, and only there: written
// || f || the letter stood apart from its bars, in every paper with a norm. LaTeX sets nothing between them, and the space it does
// set is recorded with the bar.

const (
	relationSpace = 2.5 // a quarter of an em: a bar with so much on both sides is a relation (\mid, \parallel)
	thinSpace     = 1.0 // so much before a bar, and less than twice that, is the space behind an operator, which Typst leaves out before a bar
)

// barText writes a bar with the space LaTeX set at it; false for any other node.
func barText(nodes []*xmltree.Node, index int) (string, bool) {
	node := nodes[index]
	bar := mathNames[strtext.Strip(node.Content())]
	if text := strtext.Strip(node.Content()); text == "|" {
		bar = text
	}
	if node.Name != "mo" || bar != "|" && bar != "||" {
		return "", false
	}
	before, after := Length(node.Attrs["lspace"]), Length(node.Attrs["rspace"])
	switch {
	case before >= relationSpace && after >= relationSpace:
		return `class("relation", ` + bar + ")", true
	case before >= thinSpace && before < 2*thinSpace && index > 0 && !punctuation(nodes[index-1]):
		return "thin" + bar, true
	}
	return bar, true
}

func punctuation(node *xmltree.Node) bool {
	return slices.Contains([]string{",", ";"}, strtext.Strip(node.Content()))
}

// besideBar is what stands between two tokens one of which is a bar on the side of the other, "" for nothing; false when neither is,
// or when Typst would read the two together as another sign (||, [|, |->).
func besideBar(first, second string) (string, bool) {
	ends, begins := endsInBar(first), strings.HasPrefix(second, "|")
	if !ends && !begins {
		return "", false
	}
	last, _ := utf8.DecodeLastRuneInString(first)
	next, _ := utf8.DecodeRuneInString(second)
	switch {
	case ends && begins, begins && last == '[', ends && next == ']':
		return `""`, true
	case begins:
		return "", last != '\\'
	case !unicode.IsLetter(next) && !unicode.IsDigit(next) && !strings.ContainsRune(`"({[)},;`, next):
		return "", false
	case last != '|' && !strings.ContainsRune(`)},;`, next): // ||f||_X g: the letter is no part of the script
		return `""`, true
	}
	return "", true
}

// endsInBar: the token's last sign is a bar, or a bar with its scripts.
func endsInBar(token string) bool {
	at := strings.LastIndexByte(token, '|')
	if at < 0 || at > 0 && token[at-1] == '\\' {
		return false
	}
	return onlyScripts(token[at+1:])
}

func onlyScripts(rest string) bool {
	for rest != "" {
		if rest[0] != '_' && rest[0] != '^' {
			return false
		}
		rest = rest[1:]
		length := scriptLength(rest)
		if length == 0 {
			return false
		}
		rest = rest[length:]
	}
	return true
}

// scriptLength is how much of the text its first piece takes: what stands in brackets, or a run of letters and digits.
func scriptLength(text string) int {
	if !strings.HasPrefix(text, "(") {
		end := strings.IndexFunc(text, func(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) && char != '.' })
		if end < 0 {
			return len(text)
		}
		return end
	}
	depth, quoted := 0, false
	for index := range len(text) {
		switch char := text[index]; {
		case char == '"':
			quoted = !quoted
		case quoted:
		case char == '(':
			depth++
		case char == ')':
			if depth--; depth == 0 {
				return index + 1
			}
		}
	}
	return 0
}

// fenceHeight is the attribute with the printed height of a bracket of \left or \right in ems (tex/relatex-math-fences.lua).
const fenceHeight = "data-relatex-height"

// grownFences gives the brackets of a row that LaTeX had grow, \left( a/b \right], their printed height in a formula in a line of text:
// there Typst has them at the height of a letter (relatex-setup). In a display they grow by themselves (stretchedBars).
func (m *MathWriter) grownFences(row *xmltree.Node, written string) string {
	if m.whole == displaySize {
		return stretchedBars(row, written)
	}
	inside := row.Elements()
	if len(inside) < 3 {
		return written
	}
	first, last := inside[0], inside[len(inside)-1]
	if !fence(first) || !fence(last) || first.Attrs["stretchy"] == "false" || last.Attrs["stretchy"] == "false" {
		return written
	}
	size, tall := fenceSize(first)
	if !tall {
		return written
	}
	if strings.Contains(written, "mat(") {
		size = "#100%" // the rows of a matrix stand closer than LaTeX's: its brackets are as high as it is (papers4/0942)
	}
	grown := written
	if !pairedBrackets(grown) {
		grown = escapedFences(strtext.Strip(written))
	}
	if !pairedBrackets(grown) {
		return written // a bracket between them is not closed, and would end the call
	}
	return "lr(size: " + size + ", " + grown + ")"
}

// fenceSize is the printed height of a bracket for lr(), all of what is between the two where none is recorded; false for one no higher
// than a letter.
func fenceSize(fence *xmltree.Node) (string, bool) {
	printed := fence.Attrs[fenceHeight]
	if printed == "" {
		return "#100%", true
	}
	height, err := strconv.ParseFloat(printed, 64)
	return "#" + strconv.FormatFloat(height, 'f', -1, 64) + "em", err == nil && height > 1.05
}

// escapedFences writes two brackets of different kinds, (a, b], as signs that are no brackets of Typst's own.
func escapedFences(written string) string { return escapedStart(escapedEnd(written)) }

const typstBrackets = "([{)]}"

func escapedStart(written string) string {
	if written != "" && strings.IndexByte(typstBrackets, written[0]) >= 0 {
		return `\` + written
	}
	return written
}

func escapedEnd(written string) string {
	if end := len(written) - 1; end > 0 && strings.IndexByte(typstBrackets, written[end]) >= 0 && written[end-1] != '\\' {
		return written[:end] + `\` + written[end:]
	}
	return written
}

// lastCommaKept is what stands in a call with the comma it ends in as a sign of the formula: Typst drops the last comma of a call's
// arguments (papers4/1108, a line of a long list that goes on in the next).
func lastCommaKept(written string) string {
	line := strings.TrimRight(written, " ")
	if runes := []rune(line); strings.HasSuffix(line, ",") && !escapedAt(runes, len(runes)-1) {
		return line[:len(line)-1] + `\,`
	}
	return written
}

// stretchedBars has the two fences of a row grow with what stands in it when one of them is a bar or an angle, floor or ceiling bracket:
// \left| a/b \right|. Typst lets two round, square or curly brackets grow by itself, all others only in lr() (books/0002).
func stretchedBars(row *xmltree.Node, written string) string {
	inside := row.Elements()
	if len(inside) < 2 {
		return written
	}
	first, last := inside[0], inside[len(inside)-1]
	if grownAlone(first, last) || grownAlone(last, first) {
		return loneFence(inside, written)
	}
	if len(inside) < 3 {
		return written
	}
	if !stretching(first, last) && (!fence(first) || !fence(last) || !strings.HasPrefix(written, "|") && !strings.HasSuffix(written, "|")) {
		return written
	}
	if slices.ContainsFunc(inside, func(node *xmltree.Node) bool { return strtext.Strip(node.Content()) == ";" }) || !pairedBrackets(written) {
		return written // the one would end an argument of lr(), the other the call
	}
	return "lr(" + written + ")"
}

// stretching tells whether the two ends of a row are brackets that grow with it one of which Typst leaves small, ⟨a/b⟩ or ⌊a/b⌋, of \left and
// \right or, without a mark, of \overwithdelims.
func stretching(first, last *xmltree.Node) bool {
	left, right := strtext.Strip(first.Content()), strtext.Strip(last.Content())
	if first.Name != "mo" || last.Name != "mo" || !strings.Contains("⟨⌊⌈([{|", left) || !strings.Contains("⟩⌋⌉)]}|", right) ||
		!strings.Contains("⟨⌊⌈", left) && !strings.Contains("⟩⌋⌉", right) || left == "" || right == "" {
		return false
	}
	_, tall := fenceSize(first)
	return tall && first.Attrs["stretchy"] != "false" && last.Attrs["stretchy"] != "false"
}

func fence(node *xmltree.Node) bool {
	return node.Name == "mo" && node.Attrs["fence"] == "true" && strtext.Strip(node.Content()) != ""
}

// pairedBrackets: every bracket of the text outside its words is closed by one of its kind, in order: { x | is none.
func pairedBrackets(text string) bool {
	open, quoted := []byte{}, false
	for index := 0; index < len(text); index++ {
		char := text[index]
		if at := strings.IndexByte(")]}", char); at >= 0 && !quoted {
			if len(open) == 0 || open[len(open)-1] != "([{"[at] {
				return false
			}
			open = open[:len(open)-1]
			continue
		}
		switch {
		case char == '\\':
			index++
		case char == '"':
			quoted = !quoted
		case !quoted && strings.IndexByte("([{", char) >= 0:
			open = append(open, char)
		}
	}
	return len(open) == 0
}

// grownAlone tells whether a bracket that LaTeX had grow stands at one end of a row and none at the other: \left. a \right\}.
func grownAlone(bracket, other *xmltree.Node) bool {
	if !fence(bracket) || fence(other) || bracket.Attrs[fenceHeight] == "" {
		return false
	}
	_, tall := fenceSize(bracket)
	return tall
}

// unpackedRow is what a row that ends in a space holds; one whose first bracket grows with it stays a row, before its last spaces.
func unpackedRow(row *xmltree.Node, inside []*xmltree.Node) []*xmltree.Node {
	end := len(inside)
	for end > 0 && inside[end-1].Name == "mspace" {
		end--
	}
	if end < 2 || !grownAlone(inside[0], inside[end-1]) {
		return inside
	}
	kept := *row
	kept.Children = inside[:end]
	return append([]*xmltree.Node{&kept}, inside[end:]...)
}

// loneFence has such a bracket grow with its row, which Typst does by itself only for a pair (books/0001, "Maxwell's
// equations"). Only its own side is escaped: at the other a binom(n, i) may end, or a space, and its bracket belongs to the call (books/0002).
func loneFence(inside []*xmltree.Node, written string) string {
	grown := strtext.Strip(written)
	if fence(inside[0]) {
		grown = escapedStart(grown)
	} else {
		grown = escapedEnd(grown)
	}
	if !slices.ContainsFunc(inside, func(node *xmltree.Node) bool { return !fence(node) && prints(node) }) {
		return written // it stands alone
	}
	if strings.HasPrefix(grown, "cases(") {
		return written // it draws the brace itself
	}
	if slices.ContainsFunc(inside, func(node *xmltree.Node) bool { return strtext.Strip(node.Content()) == ";" }) || !pairedBrackets(grown) {
		return written // as in stretchedBars
	}
	return "lr(" + lastCommaKept(grown) + ")"
}
