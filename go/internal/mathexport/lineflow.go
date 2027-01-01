package mathexport

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// A box of one line holds its pieces where TeX's fonts put them. The browser draws the words of a \text box, a name or a
// column in a font of its own, and a wider one ran into the sign after it. The pieces of such a box follow each other
// instead: each is as wide as TeX's distance to the next one, and wider where the browser's signs need it.

// roomForSigns is the style of a box that is at least as wide as what the browser draws in it.
const roomForSigns = "min-width:max-content"

// sameLine is the largest distance in points of two pieces of one line: half the text size, more than the rise of a
// superscript in text and less than the distance of two lines.
const sameLine = 6

// narrowLetter is a width in points that a run of letters takes on average in every text font at the page's size. Where
// TeX leaves less than that to the next piece, its author set the one over the other.
const narrowLetter = 2

// linePieces is a box of one line with the pieces in it and TeX's distance from each to the next.
type linePieces struct {
	box  *Node
	size boxSize
	// first is what the box begins with: a piece, an edge or a blank.
	first     *Node
	pieces    []*Node
	distances []float64
	// edges are the lines as wide as the box: above and below a frame, under words.
	edges []*Node
	// blanks are the pieces with nothing on them.
	blanks []*Node
	// ends is whether the next column begins where the box ends: it then grows to the left.
	ends bool
}

// linesOf lists the boxes of one line in a formula. Their pieces are recognized by their sizes, so growBoxes comes later.
func linesOf(root *Node) []linePieces {
	found, ends := []linePieces{}, map[*Node]bool{}
	var walk func(node *Node)
	walk = func(node *Node) {
		for _, cell := range cellsBeforeColumn(node) {
			ends[cell] = true
		}
		if line, ok := lineOf(node); ok {
			line.ends = ends[node]
			found = append(found, line)
		}
		for _, child := range node.Elements() {
			walk(child)
		}
	}
	walk(root)
	return found
}

// piecesOf lists what a box holds, without the row around it.
func piecesOf(box *Node) []*Node {
	pieces := box.Elements()
	if len(pieces) == 1 && pieces[0].Name == "mrow" {
		return pieces[0].Elements()
	}
	return pieces
}

// cellsBeforeColumn lists the first cells of an array's lines that end where the next cell of their line begins. Such a
// column is set flush right: what the browser needs more goes to the left, and the columns after it stay in line.
func cellsBeforeColumn(array *Node) []*Node {
	if size, ok := sizeOf(array); !ok || size.width <= 0 {
		return nil
	}
	found, starts := []*Node{}, map[float64]bool{}
	pieces := piecesOf(array)
	for index, piece := range pieces {
		offset, _ := pointValue(piece, "voffset")
		cell := onlyBox(piece)
		if !placed(piece) || cell == nil || starts[offset] {
			continue
		}
		starts[offset] = true
		if index+1 < len(pieces) && beginsAt(pieces[index+1], offset, length(piece, "lspace")+length(cell, "width")) {
			found = append(found, cell)
		}
	}
	return found
}

func beginsAt(piece *Node, offset, start float64) bool {
	return placed(piece) && near(length(piece, "voffset"), offset) && near(length(piece, "lspace"), start)
}

func lineOf(box *Node) (linePieces, bool) {
	size, ok := sizeOf(box)
	if !ok || size.width <= 0 {
		return linePieces{}, false
	}
	line, ink := linePieces{box: box, size: size}, onlyInk(box)
	lowest, highest := math.Inf(1), math.Inf(-1)
	for _, piece := range piecesOf(box) {
		if !placed(piece) || !piece.Has("lspace") {
			return linePieces{}, false
		}
		if line.first == nil {
			line.first = piece
		}
		if isEdge(piece, size, ink) {
			line.edges = append(line.edges, piece)
			continue
		}
		if !hasInk(piece) {
			line.blanks = append(line.blanks, piece)
			continue
		}
		line.pieces = append(line.pieces, piece)
		if offset, _ := pointValue(piece, "voffset"); !isUpright(piece, offset) {
			lowest, highest = min(lowest, offset), max(highest, offset)
		}
	}
	for index, piece := range line.pieces {
		start, _ := pointValue(piece, "lspace")
		end := size.width
		if index+1 < len(line.pieces) {
			end, _ = pointValue(line.pieces[index+1], "lspace")
		}
		if start < 0 || end < start-sameLength {
			return linePieces{}, false
		}
		line.distances = append(line.distances, max(end-start, 0))
	}
	return line, len(line.pieces) > 0 && highest-lowest <= sameLine
}

// isUpright reports whether a piece is an upright rule through the baseline, as at the ends of a framed formula. Its offset is
// that of its foot, not that of a line.
func isUpright(piece *Node, offset float64) bool {
	parts := piece.Elements()
	if len(parts) != 1 || parts[0].Name != "mspace" || !parts[0].Has("mathbackground") {
		return false
	}
	height, _ := pointValue(parts[0], "height")
	width, _ := pointValue(parts[0], "width")
	return height > width && offset <= 0 && offset+height > 0
}

// hasInk reports whether a piece shows something. One that shows nothing, a strut, keeps TeX's place in the line.
func hasInk(piece *Node) bool {
	return slices.ContainsFunc(piece.Descendants(), func(node *Node) bool {
		return node.Has("mathbackground") || !slices.Contains([]string{"mrow", "mstyle", "mpadded", "mspace"}, node.Name)
	})
}

// flow lets the pieces of the line follow each other. The room before the first one is padding, so that it stays when the
// piece needs more than TeX's distance.
func (line linePieces) flow() {
	for index, piece := range line.pieces {
		if start, _ := pointValue(piece, "lspace"); index == 0 && start != 0 {
			appendStyle(piece, "padding-inline-start:"+piece.Get("lspace"))
		}
		piece.RemoveAttribute("lspace")
		setPoints(piece, "width", line.distances[index])
		if fits(piece, line.distances[index]) {
			appendStyle(piece, roomForSigns)
		}
	}
	appendStyle(line.box, roomForSigns)
	line.closeWords()
	line.drawEdges()
	if line.box.smallPrint {
		line.closeUp()
	}
	if line.ends {
		appendStyle(line.box, "transform:translateX(calc("+line.box.Get("width")+" - 100%))")
	}
}

// fits reports whether TeX left a piece the room of its signs; where it did not, they stand over the next piece on
// purpose, as those of \rlap.
func fits(piece *Node, distance float64) bool {
	if box := onlyBox(piece); box != nil {
		width, ok := pointValue(box, "width")
		return ok && width > 0 && width <= distance+sameLength
	}
	letters := 0
	for _, node := range piece.Descendants() {
		if slices.Contains([]string{"mi", "mn", "mo", "mtext"}, node.Name) {
			text, _ := node.TextValue()
			letters += utf8.RuneCountInString(strings.Trim(strings.Join(strings.Fields(text), ""), "\u2061\u2062\u2063\u2064"))
		}
	}
	return letters > 0 && distance >= narrowLetter*float64(letters)
}
