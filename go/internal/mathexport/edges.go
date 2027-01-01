package mathexport

import (
	"cmp"
	"math"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// The lines above and below a framed formula and the line under a word are as wide as their box. They are no signs of the line:
// the box grows with its signs (lineFlow), and these lines with the box.

// isEdge reports whether a piece is a line as wide as the box it is in, black or in the ink of the whole box: the box draws it in its own.
func isEdge(piece *Node, box boxSize, ink string) bool {
	line := onlyLine(piece)
	return line != nil && (line.ink == "" || line.ink == mathml.InkBlack || line.ink == ink) && near(length(piece, "lspace"), 0) &&
		math.Abs(length(line, "width")-box.width) <= sameLength && length(line, "height")+length(line, "depth") < length(line, "width")
}

// onlyInk is the one ink of all that a box shows, black where there are several.
func onlyInk(box *Node) string {
	ink := ""
	for _, node := range box.Descendants() {
		if node.ink != "" && ink != "" && node.ink != ink {
			return mathml.InkBlack
		}
		ink = cmp.Or(ink, node.ink)
	}
	return ink
}

func onlyLine(piece *Node) *Node {
	parts := piece.Elements()
	if len(parts) != 1 || parts[0].Name != "mspace" || !parts[0].Has("mathbackground") {
		return nil
	}
	return parts[0]
}

// drawEdges draws the edges of a box as wide as the page makes it, and the bars at the two sides of a frame. The edges of TeX's width
// would follow the signs: they keep their numbers and are hidden. Each line stands at its distance from the lower side of the box, for
// the bars of a frame reach over its upper side, and is a pixel thick at least: a thinner one falls between two. The strokes of a sign
// made of lines (the two uprights of ⫫) stand inside its box and are no bars (papers/0059).
func (line linePieces) drawEdges() {
	if len(line.edges) == 0 {
		return
	}
	layers := []string{}
	for _, edge := range line.edges {
		layers = append(layers, line.layer("left", edge, "100%", "max(1px,"+pointText(thickness(edge))+")"))
		appendStyle(onlyLine(edge), "visibility:hidden")
		if edge != line.first {
			// Behind the signs it would reach as far again to the right, and a display would scroll there over nothing (books/0001).
			appendStyle(edge, "transform:translateX(-"+onlyLine(edge).Get("width")+")")
		}
	}
	for index, bar := range []*Node{line.pieces[0], line.pieces[len(line.pieces)-1]} {
		if offset, _ := pointValue(bar, "voffset"); isUpright(bar, offset) && line.atSide(index, bar) {
			layers = append(layers, line.layer([]string{"left", "right"}[index], bar,
				"max(1px,"+pointText(length(onlyLine(bar), "width"))+")", pointText(thickness(bar))))
		}
	}
	appendStyle(line.box, "background:"+strings.Join(layers, ","))
}

// atSide is whether the first piece of a line begins where its box does, or the last one ends where the box does.
func (line linePieces) atSide(side int, bar *Node) bool {
	if side == 0 {
		return !strings.Contains(bar.Get("style"), "padding-inline-start:")
	}
	return near(line.distances[len(line.distances)-1], length(onlyLine(bar), "width"))
}

// layer is one line of a frame as a background: the side it begins at, its place, width and height.
func (line linePieces) layer(side string, piece *Node, width, height string) string {
	place := line.size.depth + length(piece, "voffset") - length(onlyLine(piece), "depth")
	return "linear-gradient(currentColor,currentColor) " + side + " 0 bottom " + pointText(place) + "/" + width + " " + height + " no-repeat"
}

func thickness(piece *Node) float64 {
	return length(onlyLine(piece), "height") + length(onlyLine(piece), "depth")
}

func pointText(value float64) string { return strconv.FormatFloat(value, 'f', 6, 64) + "pt" }
