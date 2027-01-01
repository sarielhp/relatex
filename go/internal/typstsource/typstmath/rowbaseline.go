package typstmath

import (
	"slices"
	"strings"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// How far, in points, the voffset of a box may stand over its row's baseline: the voffset is the place of the first
// character, the numerator's of a fraction or a large operator, which its font hangs from the top (9.5 points for the
// sum and 13.6 for the integral of a display), the delimiter's before a fraction (16.9 points, papers2/0511), or a
// letter's under a bar.
const (
	raisedSpread    = 14.0
	fractionInFence = 17.0
	barSpread       = 11.0
)

// sameRow reports whether a box right of the one before it, whose first character stands this much higher, is in its
// row: on its baseline, or above or below by what one of the two may be raised.
func sameRow(beforeRise, rise, higher float64) bool {
	return higher <= max(rise, baselineSpread) && -higher <= max(beforeRise, baselineSpread)
}

// rise is how far the first character a node prints may stand above the node's baseline: that of a large operator or
// delimiter, of a fraction, a radical or a table, or under a mark; zero for any other.
func rise(node *xmltree.Node) float64 {
	for {
		switch node.Name {
		case "mfrac", "mroot", "msqrt", "mtable":
			return raisedSpread
		}
		first := firstPrinting(node)
		switch {
		case first == nil && node.Name == "mo" && (node.Attrs["fence"] == "true" || strings.ContainsAny(node.Content(), largeOperators)):
			return raisedSpread
		case first == nil:
			return 0
		case first.Attrs["fence"] == "true" && holdsFraction(node):
			return fractionInFence
		case node.Name == "mover" || node.Name == "munderover":
			return max(barSpread, rise(first))
		}
		node = first
	}
}

// holdsFraction reports whether a node is a fraction or has one inside.
func holdsFraction(node *xmltree.Node) bool {
	return node.Name == "mfrac" || slices.ContainsFunc(node.Elements(), holdsFraction)
}

// firstPrinting is the first element of a node that prints, nil for one without elements.
func firstPrinting(node *xmltree.Node) *xmltree.Node {
	for _, part := range node.Elements() {
		if strtext.Strip(part.Content()) != "" {
			return part
		}
	}
	return nil
}

// chunkBaseline is the baseline of a placed box. Its voffset is where its first character stands, so the places of the
// boxes inside it that hold this character are taken off: the first period of a \vdots stands 7.97 points up. A
// box that begins with a space, as a \ddots does, has its place on the baseline.
func chunkBaseline(chunk *xmltree.Node) float64 {
	baseline := Length(chunk.Attrs["voffset"])
	for part := firstPrinting(chunk); part != nil; part = firstPrinting(part) {
		if elements := part.Elements(); len(elements) > 0 && elements[0].Name == "mspace" {
			break
		}
		if _, placed := part.Attrs["lspace"]; placed && positionedChunk(part) {
			baseline -= Length(part.Attrs["voffset"])
		}
	}
	return baseline
}
