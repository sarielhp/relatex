package mathexport

import (
	"slices"
	"strings"
)

// The boxes of a formula have the size TeX measured in its own fonts. A browser draws in the reader's fonts and lays some
// parts out taller (the rows of a matrix), and a display is cut off at the edge of its box, for it scrolls sideways.

// growBoxes lets the boxes of a formula grow with what the browser draws in them. TeX's size stays the smallest one, as
// a strut, and a piece TeX placed above or below the line takes its place there in the size too: voffset moves the ink
// alone. A delimiter set to a size keeps its box, and so does a box its author gave no height.
func growBoxes(node *Node) {
	size, ok := sizeOf(node)
	offset, _ := pointValue(node, "voffset")
	if placed(node) {
		roomForPiece(node, offset)
	} else if ok && offset == 0 && size.height+size.depth > 0 && !holdsFence(node) {
		strut := &Node{Name: "mspace", Parent: node}
		strut.SetAttribute("width", "0pt")
		strut.SetAttribute("height", node.Get("height"))
		strut.SetAttribute("depth", node.Get("depth"))
		dropHeight(node)
		node.setElements(append([]*Node{strut}, node.Elements()...))
	}
	for _, child := range node.Elements() {
		growBoxes(child)
	}
}

// roomForPiece gives a piece of a box the height of its content, at the place TeX put it. A blank, which stands for a bracket the browser
// draws, is moved there as well, and to the left of its place: a browser lets a display scroll as far as the blank reaches from the line,
// down (papers6/1340) and to the right (papers4/1017).
func roomForPiece(piece *Node, offset float64) {
	dropHeight(piece)
	switch source := piece.Get("voffset"); {
	case offset > leastRaise && depthWithin(piece) > leastRaise && !inFraction(piece):
		// The box moves as a whole: with voffset it would still reach below the line, and a display would scroll as far (books/0007).
		// In a fraction it reaches below its line alone, and browsers would add the shifts of rules on rules to the room between them.
		piece.RemoveAttribute("voffset")
		appendStyle(piece, "position:relative;bottom:"+source+";margin-top:"+source+";margin-bottom:-"+source)
	case offset > 0:
		appendStyle(piece, "padding-top:"+source+";margin-bottom:-"+source)
	case offset < 0:
		appendStyle(piece, "padding-bottom:"+strings.TrimPrefix(source, "-"))
	}
	if children := piece.Elements(); len(children) == 1 && children[0].Name == "mspace" && !children[0].Has("mathbackground") {
		moveBlank(piece, children[0], offset)
	}
}

// leastRaise is, in points, what a raised box may reach below its place unseen: the room under a display is 9 pt.
const leastRaise = 6

func inFraction(node *Node) bool {
	for ; node != nil; node = node.Parent {
		if node.Name == "mfrac" {
			return true
		}
	}
	return false
}

// depthWithin is the depth TeX measured of what a piece holds: of the deepest box on its line, such as an inference rule beside its name.
func depthWithin(piece *Node) float64 {
	deepest := 0.0
	for _, child := range piece.Elements() {
		switch child.Name {
		case "mrow", "mstyle":
			deepest = max(deepest, depthWithin(child))
		case "mpadded":
			if size, ok := sizeOf(child); ok && length(child, "voffset") == 0 {
				deepest = max(deepest, size.depth)
			}
		}
	}
	return deepest
}

// moveBlank takes a blank back by how far it reaches to the right of the line and below it.
func moveBlank(piece, blank *Node, offset float64) {
	var moves []string
	for _, reach := range []struct {
		node *Node
		name string
	}{{piece, "lspace"}, {blank, "width"}} {
		if points, _ := pointValue(reach.node, reach.name); points > 0 {
			moves = append(moves, "translateX(-"+reach.node.Get(reach.name)+")")
		}
	}
	if offset > 0 {
		moves = append(moves, "translateY(-"+piece.Get("voffset")+")")
	}
	if len(moves) > 0 {
		appendStyle(piece, "transform:"+strings.Join(moves, " "))
	}
}

func dropHeight(node *Node) {
	node.RemoveAttribute("height")
	node.RemoveAttribute("depth")
}

// holdsFence reports whether a box is that of one delimiter set to a size (FenceBox).
func holdsFence(box *Node) bool {
	descendants := box.Descendants()
	return !slices.ContainsFunc(descendants, func(node *Node) bool { return node.Name == "mi" || node.Name == "mn" || node.Name == "mtext" }) &&
		slices.ContainsFunc(descendants, func(node *Node) bool { return node.Has("minsize") })
}

// boxSize is the size TeX measured of a box, in points.
type boxSize struct{ width, height, depth float64 }

// sizeOf is the size of an mpadded that states all of it.
func sizeOf(node *Node) (boxSize, bool) {
	if node.Name != "mpadded" {
		return boxSize{}, false
	}
	width, wide := pointValue(node, "width")
	height, high := pointValue(node, "height")
	depth, deep := pointValue(node, "depth")
	return boxSize{width, height, depth}, wide && high && deep
}

// sameLength is the difference in points of two lengths that are one: each is written with six decimals.
const sameLength = 0.01

// centreRows moves the rows of an array to where its box stands. TeX centres an array on the axis of the formula, or its
// author raises it: the box around it has the array's width and whole height, and another baseline. The collector places
// a centred array on the baseline of that box, so that its rows stood too high by the difference and the first ones above
// the box; a raised one has the difference as the box's offset, which moves the ink out of the box the browser lays out.
func centreRows(node *Node) {
	array, lift := movedArray(node)
	if array == nil {
		return
	}
	rows := piecesOf(array)
	if slices.ContainsFunc(rows, func(row *Node) bool { return !placed(row) }) {
		return
	}
	for _, row := range rows {
		offset, _ := pointValue(row, "voffset")
		setPoints(row, "voffset", offset+lift)
	}
	array.SetAttribute("height", node.Get("height"))
	array.SetAttribute("depth", node.Get("depth"))
	node.RemoveAttribute("voffset")
}

// movedArray is the array a box of its size holds on another baseline, and how far TeX lifted it; nil without one.
func movedArray(node *Node) (*Node, float64) {
	outer, ok := sizeOf(node)
	if !ok {
		return nil, 0
	}
	array, offset := onlyBox(node), length(node, "voffset")
	centred := array != nil && placedOnLine(array)
	if centred {
		array = onlyBox(array)
	}
	if array == nil || length(array, "voffset") != 0 {
		return nil, 0
	}
	inner, ok := sizeOf(array)
	lift := outer.height - inner.height
	if !ok || near(lift, 0) || !near(outer.width, inner.width) || !near(outer.height+outer.depth, inner.height+inner.depth) {
		return nil, 0
	}
	if centred && offset == 0 || near(offset, lift) {
		return array, lift
	}
	return nil, 0
}

func near(a, b float64) bool { return a-b < sameLength && b-a < sameLength }

// placed is a piece of a box that TeX's place alone sets: it has no size of its own.
func placed(node *Node) bool {
	size, ok := sizeOf(node)
	return ok && size == boxSize{} && node.Has("voffset")
}

func placedOnLine(node *Node) bool {
	offset, _ := pointValue(node, "voffset")
	return placed(node) && offset == 0
}

// onlyBox is the box a piece holds and nothing beside it, or nil.
func onlyBox(node *Node) *Node {
	for {
		children := node.Elements()
		if len(children) != 1 || !slices.Contains([]string{"mrow", "mstyle", "mpadded"}, children[0].Name) {
			return nil
		}
		if node = children[0]; node.Name == "mpadded" {
			return node
		}
	}
}
