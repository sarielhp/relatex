package mathexport

import (
	"slices"
	"strings"
)

// A \left( ... \right) pair around content of ordinary height reaches the browser as stretchy
// fences, and Chromium draws a stretchy fence from a size variant with side bearings: "G ( m )"
// where TeX sets "G(m)". TeX itself takes the plain delimiter whenever the content is not taller
// than it, so such fences are marked stretchy="false" and the browser draws the plain glyph.
var (
	softContent = map[string]bool{"mi": true, "mn": true, "mo": true, "mtext": true, "mspace": true,
		"mrow": true, "msub": true, "msup": true, "msubsup": true, "mstyle": true, "mpadded": true}
	largeOperators = "∑∏∐∫∬∭∮∯∰⋀⋁⋂⋃⨀⨁⨂⨃⨄⨅⨆"
)

// middleBars are the signs of \middle that a browser stretches at the ends of a row and not between two parts (papers5/1513).
const middleBars = "|‖∥/\\"

// softFences marks the fences of every \left...\right row with ordinary content as not stretchy, and the bars of \middle in the
// other ones as stretchy.
func softFences(node *Node) {
	if node.Name == "mrow" {
		softRow(node.Elements())
	}
	for _, child := range node.Elements() {
		softFences(child)
	}
}

func softRow(children []*Node) {
	if len(children) < 2 {
		return
	}
	if at := strutFence(children); at >= 0 {
		children[at].RemoveAttribute("stretchy")
		return
	}
	first, last := children[0], children[len(children)-1]
	if !texFence(first) || !texFence(last) {
		return
	}
	inside := children[1 : len(children)-1]
	if slices.ContainsFunc(inside, func(child *Node) bool { return !softInside(child) }) || extentOf(inside, mathStyle{scale: 1}).delimiter(1) > softestFence {
		stretchBars(inside)
		return
	}
	first.SetAttribute("stretchy", "false")
	last.SetAttribute("stretchy", "false")
}

// strutFence is the place of the one delimiter in a row of invisible struts, one of them taller than a line, or -1: the \left(\vrule\right.
// that blkarray draws the brackets of a block with. LuaMML takes such a row for the sign alone and writes it as not stretchy.
func strutFence(children []*Node) int {
	at, tall := -1, false
	for index, child := range children {
		switch {
		case child.Name == "mspace":
			tall = tall || tallBox(child)
		case at < 0 && child.Name == "mo" && child.Get("fence") == "true" && child.Get("symmetric") == "true" && child.Get("stretchy") == "false":
			at = index
		default:
			return -1
		}
	}
	if !tall {
		return -1
	}
	return at
}

// stretchBars stretches the bars that \middle set between the parts of a tall row.
func stretchBars(inside []*Node) {
	for _, child := range inside {
		if text, _ := child.TextValue(); texFence(child) && text != "" && strings.Contains(middleBars, text) {
			child.SetAttribute("stretchy", "true")
		}
	}
}

// texFence is a delimiter written by \left or \right: fence and symmetric, no explicit size.
func texFence(node *Node) bool {
	return node.Name == "mo" && node.Get("fence") == "true" && node.Get("symmetric") == "true" &&
		!node.Has("stretchy") && !node.Has("minsize") && !node.Has("maxsize")
}

func softInside(node *Node) bool {
	if !softContent[node.Name] {
		return false
	}
	if node.Name == "mo" {
		text, _ := node.TextValue()
		if strings.ContainsAny(text, largeOperators) {
			return false
		}
	}
	if tallBox(node) {
		return false
	}
	for _, child := range node.Elements() {
		if !softInside(child) {
			return false
		}
	}
	return true
}

// A box reaches further from the axis of a formula than a plain delimiter does, in points of the page's text (FitToPage): the
// rows of a matrix with an empty cell are placed in a box, and are no mtable. An invisible strut does so too: blkarray sets the
// brackets of a block around one (papers6/0004).
const (
	axisHeight = 0.25 * pageRootPoints
	plainReach = 0.9 * pageRootPoints
)

func tallBox(node *Node) bool {
	if node.Name != "mpadded" && node.Name != "mspace" {
		return false
	}
	height, _ := pointValue(node, "height")
	depth, _ := pointValue(node, "depth")
	raised, _ := pointValue(node, "voffset")
	return max(height+raised-axisHeight, depth-raised+axisHeight) > plainReach
}
