package mathexport

import "slices"

// lineParts are the parts of a formula whose content stands on a line of its own size: a box in them can be as tall as what it holds.
var lineParts = []string{"math", "semantics", "mrow", "mstyle", "mpadded", "mtable", "mtr", "mtd"}

// Taller than a line and the room above and below a display (12 px), in points: what stands out of a box without height as far as that is
// cut off at the edge of the display.
const (
	tallAbove = 16
	tallBelow = 10
)

// openSmashed gives the tall boxes of a display that their author gave no height (\smash{\underbrace{..}_{..}}) the height of their
// content. On the printed page they reach into the space of the next line; a browser cuts a display off at its edge, for it
// scrolls sideways (books/0004). The brackets beside such a box keep the size TeX gave them.
func openSmashed(root *Node) {
	if root.Get("display") != "block" {
		return
	}
	openBoxes(root)
}

func openBoxes(node *Node) {
	if smashedTall(node) {
		dropHeight(node)
	}
	for _, child := range node.Elements() {
		if slices.Contains(lineParts, child.Name) {
			openBoxes(child)
		}
	}
}

// smashedTall reports whether a box without height and depth, but with a width, holds one that is taller than a line.
func smashedTall(node *Node) bool {
	size, ok := sizeOf(node)
	if !ok || node.Has("voffset") || size.width <= 0 || size.height != 0 || size.depth != 0 {
		return false
	}
	held := onlyBox(node)
	if held != nil && placedOnLine(held) {
		held = onlyBox(held)
	}
	if held == nil {
		return false
	}
	inner, _ := sizeOf(held)
	return inner.height > tallAbove || inner.depth > tallBelow
}
