package mathml

import (
	"strconv"
	"strings"
)

// The delimiters of a binomial coefficient (\binom, \choose, \brack) have the size of their style and not of what is between them (The
// TeXbook, appendix G, rule 15e). TeX's record has no size of theirs, so that a browser gave them the room of the largest one its font
// has: a gap of 0.4 em at each side of the numbers (papers2/0250). They get the height a delimiter of \left has in the record.

// binomialHeights are the heights Computer Modern gives them, in ems of the size they stand in: in a line, a script and a script of a
// script (the last two are the bracket of the text), and displayBinomial in a display.
var binomialHeights = [...]string{"1.200", "1.429", "2.000"}

const (
	displayBinomial = "2.400"
	delimiterHeight = "data-relatex-height"
	// styleDelimiters are the signs that are delimiters of a binomial coefficient.
	styleDelimiters = "()[]{}|‖⟨⟩⌊⌋⌈⌉"
)

// sizeBinomials writes these heights in a formula.
func sizeBinomials(source string) string {
	if !strings.Contains(source, ` linethickness="0`) {
		return source
	}
	roots, err := parse(source)
	if err != nil || len(roots) != 1 || !sizeBinomialsIn(roots[0], 0, roots[0].Attr("display") == "block") {
		return source
	}
	var builder strings.Builder
	writeNode(&builder, roots[0])
	return builder.String()
}

// sizeBinomialsIn does so in one element of a level of scripts; display is whether TeX sets it in the style of a display.
func sizeBinomialsIn(node *Node, level int, display bool) bool {
	level, display = ownStyle(node, level, display)
	parts, changed := node.Elements(), false
	for index, part := range parts {
		deeper, shown := partStyle(node.Name, index, level, display)
		changed = sizeBinomialsIn(part, deeper, shown) || changed
		if index == 0 || index == len(parts)-1 || !withoutRule(part) || !styleDelimiter(parts[index-1]) || !styleDelimiter(parts[index+1]) {
			continue
		}
		height := displayBinomial
		if !display {
			height = binomialHeights[min(level, len(binomialHeights)-1)]
		}
		for _, delimiter := range []*Node{parts[index-1], parts[index+1]} {
			delimiter.Attrs = append([]Attribute{{Name: delimiterHeight, Value: height}}, delimiter.Attrs...)
			changed = true
		}
	}
	return changed
}

// ownStyle is the style an element states for itself, or the one it stands in.
func ownStyle(node *Node, level int, display bool) (int, bool) {
	if stated := node.Attr("displaystyle"); stated != "" {
		display = stated == "true"
	} else if node.Name == "mtable" {
		display = false
	}
	if stated, err := strconv.Atoi(node.Attr("scriptlevel")); err == nil {
		level = max(stated, 0)
	}
	return level, display
}

// partStyle is the style of the part at an index of an element: a script, a limit and a part of a small fraction are one level deeper.
func partStyle(name string, index, level int, display bool) (int, bool) {
	switch name {
	case "mfrac":
		if display {
			return level, false
		}
		return level + 1, false
	case "msub", "msup", "msubsup", "munder", "mover", "munderover", "mmultiscripts":
		if index > 0 {
			return level + 1, false
		}
	case "mroot":
		if index > 0 {
			return level + 2, false
		}
	}
	return level, display
}

// withoutRule is whether an element is a fraction without a line.
func withoutRule(node *Node) bool {
	thickness := node.Attr("linethickness")
	return node.Name == "mfrac" && thickness != "" && !stated(strings.TrimRight(thickness, "emptx"))
}

// styleDelimiter is a delimiter TeX gave the size of its style: one of \left and \right is a fence, and one of the text does not stretch.
func styleDelimiter(node *Node) bool {
	return node.Name == "mo" && node.string() != "" && node.Attr("fence") == "" && node.Attr("stretchy") == "" && node.Attr(delimiterHeight) == "" &&
		node.Attr("minsize") == "" && strings.Contains(styleDelimiters, node.string())
}
