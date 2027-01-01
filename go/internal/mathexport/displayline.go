package mathexport

import "slices"

// Some displays are printed as a line as wide as the text: a box with the formula in it, beside its number. The page takes the
// number out of that box, and a box wider than the page's room pushed the number under the formula.

// displayLine is the box a display formula consists of, alone in its rows but for empty boxes without a size (papers3/0786), nil for one
// that is no single box. It reads the box's sizes, so growBoxes comes later.
func displayLine(root *Node) *Node {
	if root.Name != "math" || root.Get("display") != "block" {
		return nil
	}
	children := root.Elements()
	if len(children) > 0 && children[0].Name == "semantics" {
		children = children[0].Elements()[:1]
	}
	children = withoutVoid(children)
	for len(children) == 1 && children[0].Name == "mrow" && len(children[0].Attrs) == 0 {
		children = withoutVoid(children[0].Elements())
	}
	if len(children) != 1 {
		return nil
	}
	if _, ok := sizeOf(children[0]); !ok {
		return nil
	}
	return children[0]
}

// withoutVoid leaves out the boxes that have no size and show nothing.
func withoutVoid(nodes []*Node) []*Node {
	return slices.DeleteFunc(slices.Clone(nodes), func(node *Node) bool {
		size, ok := sizeOf(node)
		return ok && size == boxSize{} && !hasInk(node)
	})
}

// LeftLine begins the style of the line box of a display that keeps its place at the left: as wide as printed, no wider than the page.
const LeftLine = "width:min("

// atPage takes the printed width of the text from the line box of a display, which holds one formula: the page's is another. A
// formula printed in the middle gives up its indentation, for the browser centres a display in the room it has; one printed at
// the left, or indented, keeps its place in a line no wider than that room. TeX's numbers stay in the attributes.
func (line linePieces) atPage() {
	if len(line.pieces) != 1 {
		return
	}
	line.dropBlanks()
	piece := line.pieces[0]
	box := LeftLine + line.box.Get("width") + ",100%)"
	if start := length(piece, "lspace"); start > 0 && line.centred(piece, start) {
		box = fitWidth + ";margin-inline-start:-" + piece.Get("lspace")
	}
	appendStyle(line.box, box)
	appendStyle(piece, fitWidth)
}

// dropBlanks takes the pieces with nothing on them out of the page: the empty box a fraction ends with hangs below its line, and
// the display would scroll down to it.
func (line linePieces) dropBlanks() {
	for _, piece := range line.blanks {
		appendStyle(piece, "display:none")
	}
}

// centred reports whether as much room is after the formula of a line as before it, or less: beside a number at the left TeX sets a wide
// formula in the middle of the room the number leaves (amsart, papers6/0598).
func (line linePieces) centred(piece *Node, start float64) bool {
	formula := onlyBox(piece)
	return formula != nil && line.size.width-2*start-length(formula, "width") < 2*sameLength
}
