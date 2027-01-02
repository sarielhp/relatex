package mathml

import (
	"math"
	"slices"
)

// The arrow of \cancelto{target}{part}: a \vector of the line fonts rising over the part, with the target at its head.
// It is <msup> with base <menclose notation="northeastarrow"> around the part and the target as superscript.

// StrikeArrow is the notation of the arrow of \cancelto.
const StrikeArrow = "northeastarrow"

// texPoint is one TeX point in the collector's points (big points).
const texPoint = 72 / 72.27

// labelOffset is the most TeX kerns the target from the tip (cancel.sty: -1.2pt to 1.3pt).
const labelOffset = 1.4 * texPoint

// arrowHead is what \cancelto uses with one slope: the code of the head glyph, and by how far (TeX points) the arrow
// begins before the part's middle line.
type arrowHead struct {
	head       int64
	extensions []float64
}

// arrowHeads are the slopes cancel.sty takes, by the code of the line piece in LaTeX's line fonts (8x+y-9 for the slope
// (x,y)): (4,1), (2,1), (4,3), (1,1) for a wide part and (1,4), (1,2), (3,4), (1,1) for a tall one.
var arrowHeads = map[int64]arrowHead{
	24: {58, []float64{3}}, 8: {42, []float64{3}}, 26: {62, []float64{3}}, 0: {18, []float64{3, 2}},
	3: {23, []float64{0.8}}, 1: {21, []float64{1.2}}, 19: {55, []float64{1.5}},
}

// arrowShaped is whether shipped glyphs are the pieces of one line and its head, for an arrow that begins back before
// the part (in the collector's points).
func arrowShaped(glyphs []LineGlyph, back float64) bool {
	piece, head := glyphs[0].Code, glyphs[len(glyphs)-1].Code
	shape, known := arrowHeads[piece]
	if !known || head != shape.head {
		return false
	}
	if slices.ContainsFunc(glyphs[:len(glyphs)-1], func(glyph LineGlyph) bool { return glyph.Code != piece }) {
		return false
	}
	return slices.ContainsFunc(shape.extensions, func(points float64) bool { return near(float64(points*texPoint), back) })
}

// arrowBox is the construction of \cancelto.
type arrowBox struct {
	line    stroke
	content []*Node
	target  *Node
}

// write makes node the msup of the struck part and its target.
func (b arrowBox) write(node *Node) *Node {
	part := &Node{Name: StrikeElement, Namespace: node.Namespace, Attrs: []Attribute{{Name: "notation", Value: StrikeArrow}},
		Children: []*Node{{Name: "mrow", Namespace: node.Namespace, Children: b.content}}}
	node.Name, node.Attrs, node.Children = "msup", nil, []*Node{part, b.target}
	return part
}

// arrowSign is what the arrow's own box holds: where it stands, the glyphs, and the target beside its head.
type arrowSign struct {
	x, y   float64
	pieces []LineGlyph // placed in the formula's box
	label  *Node       // the box of the target
	target *Node
}

// end is the place of the arrow's tip.
func (s arrowSign) end() (float64, float64) {
	last := s.pieces[len(s.pieces)-1]
	return last.X + last.Width, last.Y + last.Height
}

// readArrowBox reads the box \cancelto sets: the arrow, then the part, in a box of the part's size (or, with the option
// makeroom, wider by the target). Without makeroom the glyphs but the first and the target's box come once more.
func readArrowBox(node *Node) (arrowBox, bool) {
	width, raised, row, ok := strikeRow(node)
	if !ok {
		return arrowBox{}, false
	}
	parts := row.Elements()
	struck, ok := readStruck(parts[len(parts)-1])
	if !ok || !near(raised, struck.height-struck.boxHeight) {
		return arrowBox{}, false
	}
	sign, roomy, ok := readArrowSign(parts[:len(parts)-1])
	if !ok {
		return arrowBox{}, false
	}
	back, ok := arrowBack(sign, struck, width, roomy)
	if !ok || !arrowMiddle(sign, struck, back, raised) {
		return arrowBox{}, false
	}
	line := stroke{pieces: sign.pieces, up: true, arrow: true, back: back}
	box := arrowBox{line: line, content: struck.content, target: sign.target}
	return box, drawsText(struck.content) && drawsText([]*Node{sign.target})
}

// arrowBack is how far before the part the arrow begins: TeX centres arrow and part on one another, and with makeroom
// the box ends where the target does.
func arrowBack(sign arrowSign, struck struckPart, width float64, roomy bool) (float64, bool) {
	start := sign.pieces[0].X
	endX, _ := sign.end()
	if !roomy {
		return start + endX - width, near(struck.left*2+struck.own, width)
	}
	back := endX - struck.own - float64(struck.left*2)
	return back, near(start, 0) && near(width, endX+length(sign.label, "width"))
}

// arrowMiddle is whether the arrow, drawn back by the extension, is centred on the middle of the part.
func arrowMiddle(sign arrowSign, struck struckPart, back, raised float64) bool {
	first := sign.pieces[0]
	slope := first.Height / first.Width
	_, endY := sign.end()
	middle := float64((first.Y - float64(back*slope) + endY) / 2)
	return math.Abs(middle-(float64((struck.height-struck.depth)/2)-raised)) <= strokeTolerance
}

// strikeRow is the row of a struck box: a box of the width, perhaps raised or lowered in one more.
func strikeRow(node *Node) (width, raised float64, row *Node, ok bool) {
	width = length(node, "width")
	if node.Name != "mpadded" || width <= 0 {
		return 0, 0, nil, false
	}
	if inner := onlyChild(node); inner != nil && inner.Name == "mpadded" && near(length(inner, "width"), width) {
		raised, node = length(node, "voffset"), inner
	}
	row = onlyChild(node)
	return width, raised, row, row != nil && row.Name == "mrow" && len(row.Elements()) >= 2
}

// readArrowSign reads the parts before the struck one. roomy is the option makeroom, which has the arrow in one box more.
func readArrowSign(parts []*Node) (sign arrowSign, roomy, ok bool) {
	place := parts[0]
	if centred := placed(place); centred != nil {
		sign, ok = readRoomySign(place, centred)
		return sign, true, ok && len(parts) == 1
	}
	sign, ok = readSign(onlyChild(rowOf(place)), length(place, "lspace"), length(place, "voffset"))
	if !ok || !isPlace(place) || len(parts) != len(sign.pieces)+1 {
		return arrowSign{}, false, false
	}
	return sign, false, repeatsSign(parts[1:], sign)
}

// readRoomySign reads the arrow of makeroom: its baseline lies below the box's by as much as the two differ in depth.
func readRoomySign(place, centred *Node) (arrowSign, bool) {
	inner := onlyChild(centred)
	msup := onlyChild(rowOf(inner))
	if msup == nil || !isPlace(inner) || len(msup.Elements()) != 2 {
		return arrowSign{}, false
	}
	x := length(place, "lspace") + length(inner, "lspace")
	y := length(place, "voffset") + length(inner, "voffset") + length(msup.Elements()[0], "depth") - length(centred, "depth")
	sign, ok := readSign(msup, x, y)
	return sign, ok
}

// readSign reads the msup of the arrow's glyphs and the target, which stands at x, y.
func readSign(msup *Node, x, y float64) (arrowSign, bool) {
	if msup == nil || msup.Name != "msup" || len(msup.Elements()) != 2 {
		return arrowSign{}, false
	}
	box, script := msup.Elements()[0], msup.Elements()[1]
	sign := arrowSign{x: x, y: y}
	row := rowOf(box)
	if box.Name != "mpadded" || row == nil || len(row.Elements()) < 2 {
		return arrowSign{}, false
	}
	for _, place := range row.Elements() {
		glyph, drawn := lineGlyph(place)
		if !drawn {
			return arrowSign{}, false
		}
		glyph.X, glyph.Y = glyph.X+x, glyph.Y+y
		sign.pieces = append(sign.pieces, glyph)
	}
	return sign, readTarget(script, &sign)
}

// readTarget reads the superscript of the arrow: the box that holds the target, and the space TeX takes back after it.
func readTarget(script *Node, sign *arrowSign) bool {
	if script.Name != "mrow" || len(script.Elements()) != 2 || script.Elements()[1].Name != "mspace" {
		return false
	}
	sign.label = onlyChild(script.Elements()[0])
	if sign.label == nil || sign.label.Name != "mpadded" {
		return false
	}
	place := onlyChild(rowOf(sign.label))
	if !isPlace(place) {
		return false
	}
	sign.target = onlyChild(place)
	return sign.target != nil
}

// repeatsSign is whether the parts are the glyphs after the first once more, then the box of the target at the tip.
func repeatsSign(parts []*Node, sign arrowSign) bool {
	if len(parts) != len(sign.pieces) {
		return false
	}
	for index, piece := range sign.pieces[1:] {
		glyph, drawn := lineGlyph(parts[index])
		if !drawn || !sameGlyph(glyph, piece) {
			return false
		}
	}
	label := parts[len(parts)-1]
	space := onlyChild(label)
	endX, _ := sign.end()
	return isPlace(label) && space != nil && space.Name == "mspace" && math.Abs(length(label, "lspace")-endX) <= labelOffset &&
		near(total(space), total(sign.label))
}

// total is a box's height and depth: the target's box has at most .5pt of depth, and the rest counts as height.
func total(node *Node) float64 { return length(node, "height") + length(node, "depth") }

func sameGlyph(a, b LineGlyph) bool {
	return near(a.X, b.X) && near(a.Y, b.Y) && near(a.Width, b.Width) && near(a.Height, b.Height)
}
