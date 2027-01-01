package mathexport

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Where two pieces of a formula written in one line would read as another formula: the integral from 0 to 1 of 2x was "∫_0^12x", two and a
// third "21/3", and half of x "1/2x" (decision 088, amendment 2026-12-29).

const (
	// silentSigns are the invisible operators, of which the line has nothing.
	silentSigns = "\u200b\u2061\u2062\u2063\u2064"
	// emptyCellSign stands for a cell of a matrix that is empty, so that the ones after it keep their columns.
	emptyCellSign = "□"
)

// runTogether tells whether an element of a row needs a space before it: a digit behind the digit of a script or a fraction, and a fraction
// beside anything that is no operator. parts are the elements as they are written.
func runTogether(children []*Node, parts []string, index int, written string) bool {
	last, _ := utf8.DecodeLastRuneInString(strings.TrimRight(written, silentSigns))
	first, _ := utf8.DecodeRuneInString(parts[index])
	before, after := index-1, unwrapped(children[index])
	for before >= 0 && strings.Trim(parts[before], silentSigns) == "" {
		before--
	}
	if before < 0 || last == utf8.RuneError || first == utf8.RuneError || unicode.IsSpace(last) || unicode.IsSpace(first) {
		return false
	}
	prior := unwrapped(children[before])
	if prior.Name == "mo" || after.Name == "mo" {
		return false
	}
	return edgeFraction(prior, true) || edgeFraction(after, false) ||
		unicode.IsDigit(last) && unicode.IsDigit(first) && (prior.Name != "mn" || after.Name != "mn")
}

// unwrapped is what a row or a box of one element holds.
func unwrapped(node *Node) *Node {
	for slices.Contains(altWrapper, node.Name) && len(node.Elements()) == 1 {
		node = node.Elements()[0]
	}
	return node
}

// edgeFraction tells whether an element is a fraction with a line, or a row that ends or begins with one.
func edgeFraction(node *Node, atEnd bool) bool {
	for slices.Contains(altWrapper, node.Name) && len(node.Elements()) > 0 {
		parts := node.Elements()
		if node = parts[0]; atEnd {
			node = parts[len(parts)-1]
		}
	}
	return node.Name == "mfrac" && !noLine(node)
}

// scriptedBase is the base of a script: a fraction in parentheses, for 1/2^n is no power of a half.
func (m altMode) scriptedBase(base *Node) string {
	if inner := unwrapped(base); inner.Name == "mfrac" && !noLine(inner) {
		return "(" + m.node(base) + ")"
	}
	return m.node(base)
}

// cellsText is a row of a table, with a sign for each empty cell of a matrix.
func (m altMode) cellsText(row *Node, cells []*Node) string {
	parts := make([]string, len(cells))
	matrix := row.Parent != nil && !row.Parent.Has("class") && len(cells) > 1 && aloneInBrackets(row.Parent)
	for index, cell := range cells {
		parts[index] = m.node(cell)
		if matrix && strings.TrimSpace(parts[index]) == "" {
			parts[index] = emptyCellSign
		}
	}
	return strings.Join(parts, " ")
}
