package mathexport

import (
	"strconv"
	"strings"
)

// printedSpace is the attribute with the space TeX printed after a piece of a text in a formula, in ems of the text.
const printedSpace = "data-relatex-space"

// spaceStyle is the property the page keeps it with.
const spaceStyle = "padding-inline-end:"

// hasPrintedRoom reports whether TeX printed a space after a piece of a text, before or after wordRoom gave it to the words.
func hasPrintedRoom(node *Node) bool {
	return node.Has(printedSpace) || strings.Contains(node.Get("style"), spaceStyle)
}

// roomBehind is the space behind a text that wordRoom gave it, in ems.
func roomBehind(text *Node) float64 {
	_, after, _ := strings.Cut(text.Get("style"), spaceStyle)
	room, _, _ := strings.Cut(after, ";")
	value, err := strconv.ParseFloat(strings.TrimSuffix(room, "em"), 64)
	if err != nil {
		return 0
	}
	return value
}

// wordRoom keeps the space after the words of \text{if a $c$ is} before the formula in it, and at the end of \text{for all }. TeX's distance
// to the next piece has the space in it, but the letters of the page may be wider than the printed ones: they then filled it
// and the words touched the formula (papers6/1525). The room belongs to the words, so that it is added to theirs.
func wordRoom(node *Node) {
	space, ok := node.RawAttribute(printedSpace)
	if !ok {
		return
	}
	node.RemoveAttribute(printedSpace)
	if parts := node.Elements(); len(parts) == 1 && parts[0].Name != "mspace" {
		appendStyle(parts[0], spaceStyle+space)
	}
}
