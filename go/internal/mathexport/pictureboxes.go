package mathexport

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// PictureBox is a box of a formula where a picture may be printed, in TeX points. The model keeps the picture beside the formula, and
// each output puts it in its box.
type PictureBox struct {
	Width, Height, Depth float64
	Node                 *Node
	// Drawn: the box holds the letters and arrow heads of a diagram that is drawn with characters (xy-pic), each at its place.
	// They only imitate the picture, whose lines they lack.
	Drawn bool
}

// fewestPieces is the number of pieces from which a box of placed pieces may be a diagram: two entries and an arrow.
const fewestPieces = 3

// PictureBoxes are the boxes of a formula where a picture may stand, in order: an empty box, which LuaMML writes as a space of the box's
// whole size, one box in another (\vcenter{\hbox{...}}), or a drawn diagram. A space with a colour is a rule.
func PictureBoxes(formula string) (*Node, []PictureBox) {
	if !strings.Contains(formula, "<mpadded") {
		return nil, nil
	}
	root := ParseRaw(formula)
	boxes := []PictureBox{}
	var walk func(*Node)
	walk = func(node *Node) {
		for _, child := range node.Elements() {
			if box, ok := pictureBox(child); ok {
				boxes = append(boxes, box)
				continue
			}
			walk(child)
		}
	}
	walk(root)
	return root, boxes
}

func pictureBox(node *Node) (PictureBox, bool) {
	size, ok := sizeOf(node)
	box := PictureBox{Width: size.width, Height: size.height, Depth: size.depth, Node: node}
	if !ok || size.width <= 0 || size.height < 0 || size.depth < 0 || size.height+size.depth <= 0 {
		return box, false
	}
	content, inner := node, 0
	for elements := content.Elements(); len(elements) == 1 && (content.Name == "mpadded" || content.Name == "mrow"); elements = content.Elements() {
		content = elements[0]
		inner++
	}
	if content.Name != "mspace" {
		box.Drawn = drawnDiagram(content)
		return box, box.Drawn
	}
	space, ok := spaceOf(content)
	if !ok || content.Has("mathbackground") {
		return box, false
	}
	// A picture that is scaled has its own size in the inner box; the space of a plain box is as large as the box.
	whole := math.Abs(space.width-size.width) <= sameLength && math.Abs(space.height+space.depth-size.height-size.depth) <= sameLength
	return box, whole || inner > 1
}

// spaceOf is the size of a space with a width and a height.
func spaceOf(node *Node) (boxSize, bool) {
	width, _ := pointValue(node, "width")
	height, _ := pointValue(node, "height")
	depth, _ := pointValue(node, "depth")
	return boxSize{width, height, depth}, width > 0 && height+depth > 0
}

// drawnDiagram reports whether all content of a box is pieces at places of their own, among them the empty ones xy-pic sets its marks
// with.
func drawnDiagram(row *Node) bool {
	pieces := row.Elements()
	marks := 0
	for _, piece := range pieces {
		if size, ok := sizeOf(piece); !ok || size != (boxSize{}) {
			return false
		}
		if content := piece.Elements(); len(content) == 1 && content[0].Name == "mspace" {
			if _, visible := spaceOf(content[0]); !visible {
				marks++
			}
		}
	}
	return row.Name == "mrow" && len(pieces) >= fewestPieces && marks > 1
}

// fitBlanks gives an empty box a blank of its own size where the one it holds is larger: an image that is scaled leaves its own size
// in its box, and the display would be as large.
func fitBlanks(root *Node) {
	for _, node := range root.Descendants() {
		size, ok := sizeOf(node)
		if !ok || size.width <= 0 || size.height+size.depth <= 0 {
			continue
		}
		blank := node
		for elements := blank.Elements(); len(elements) == 1 && (blank.Name == "mpadded" || blank.Name == "mrow"); elements = blank.Elements() {
			blank = elements[0]
		}
		space, ok := spaceOf(blank)
		if blank.Name != "mspace" || !ok || blank.Has("mathbackground") ||
			space.width <= size.width+sameLength && space.height+space.depth <= size.height+size.depth+sameLength {
			continue
		}
		own := &Node{Name: "mspace"}
		own.SetAttribute("width", pointText(size.width))
		own.SetAttribute("height", pointText(size.height+size.depth))
		own.SetAttribute("depth", pointText(0))
		node.setElements([]*Node{own})
	}
}

// Replace puts one element with a text in the place of the box.
func (b PictureBox) Replace(name, text string) {
	b.Node.Name, b.Node.Attrs, b.Node.Children = name, nil, nil
	b.Node.SetText(text)
}

// pictureMark numbers a box while its formula is prepared for the page, which writes boxes anew.
const pictureMark = "data-picture-box"

// MarkPictureBoxes numbers the boxes of a formula (their indexes in PictureBoxes) for TakePictureMarks. root is the formula as read.
func MarkPictureBoxes(root *Node, formula string, boxes []int) {
	own, found := PictureBoxes(formula)
	if own == nil {
		return
	}
	// Both trees are read from one text.
	theirs, ours := root.Descendants(), own.Descendants()
	for _, index := range boxes {
		theirs[slices.Index(ours, found[index].Node)].SetAttribute(pictureMark, strconv.Itoa(index))
	}
}

// TakePictureMarks removes the numbers from a formula of the page and returns the way to each box: the positions of its elements below
// the formula, from 1.
func TakePictureMarks(formula string) (string, map[int][]int) {
	if !strings.Contains(formula, pictureMark) {
		return formula, nil
	}
	root := ParseRaw(formula)
	ways := map[int][]int{}
	var walk func(*Node, []int)
	walk = func(node *Node, way []int) {
		for at, child := range node.Elements() {
			path := append(slices.Clone(way), at+1)
			if number, marked := child.Attribute(pictureMark); marked {
				if index, err := strconv.Atoi(number); err == nil {
					ways[index] = path
				}
				child.RemoveAttribute(pictureMark)
			}
			walk(child, path)
		}
	}
	walk(root, nil)
	return root.String(), ways
}
