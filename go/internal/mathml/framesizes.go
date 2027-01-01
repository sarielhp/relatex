package mathml

import (
	"math"
	"strings"
)

// The page shows the letters of a formula at the size of the body text, also those TeX printed smaller. A box with a line as wide
// as itself (a frame, an underline) keeps TeX's measures, so its lines ran through the larger letters. ReadFrameSizes finds the
// size such a box was printed in, by which the page enlarges its measures.

// FrameSize is the printed size of the letters of one framed or underlined box, by the box's path in the formula, in sp.
type FrameSize struct {
	Path   string
	SizeSP int64
}

const (
	// A box printed at smallPrint/wholePrint of the body size or less is in small print: a font scaled to match another is not.
	smallPrint, wholePrint = 37, 40
	// samePoints is the rounding of two lengths written with six decimals.
	samePoints = 0.001
)

// HasFrame is whether a formula may have a box with a line as wide as itself.
func HasFrame(source string) bool { return strings.Contains(source, `mathbackground="`+InkBlack+`"`) }

// ReadFrameSizes gives, in document order, the printed size of each framed box in small print, from the letters TeX printed on its
// line. A box in a script or a fraction, or placed by its author's box among other pieces, has none, nor has one without such a letter.
func ReadFrameSizes(root *Node, glyphs []PrintedGlyph, bodySP int64) []FrameSize {
	boxes := map[*Node]bool{}
	framedBoxes(root, boxes)
	if len(boxes) == 0 {
		return nil
	}
	characters := formulaCharacters(root)
	if len(characters) > longestFormula || len(glyphs) > longestFormula {
		return nil
	}
	sizes, matched := map[*Node]int64{}, matchCharacters(characters, glyphs)
	for box := range boxes {
		tokens := map[*Node]bool{}
		textTokens(box, tokens)
		for index, character := range characters {
			if at := matched[index]; at >= 0 && tokens[character.token] && !hangs(character.token, character.text) {
				sizes[box] = max(sizes[box], glyphs[at].SizeSP)
			}
		}
	}
	found := []FrameSize{}
	eachPath(root, func(node *Node, path string) {
		if size := sizes[node]; size > 0 && size*wholePrint <= bodySP*smallPrint {
			found = append(found, FrameSize{Path: path, SizeSP: size})
		}
	})
	return found
}

// framedBoxes collects the outermost framed boxes that stand in the text's size and not among pinned pieces.
func framedBoxes(node *Node, found map[*Node]bool) {
	if framed(node) {
		found[node] = true
		return
	}
	if node.Attr("lspace") != "" && node.Name == "mpadded" || smallerStyle(node) {
		return
	}
	for index, part := range node.Elements() {
		if part.Name == "mtable" || partOnLine(node, part, index) {
			framedBoxes(part, found)
		}
	}
}

// textTokens collects the tokens of a box that stand on its line in the size of its text.
func textTokens(node *Node, found map[*Node]bool) {
	if smallerStyle(node) {
		return
	}
	found[node] = true
	for index, part := range node.Elements() {
		if part.Name == "mtable" || partOnLine(node, part, index) {
			textTokens(part, found)
		}
	}
}

func smallerStyle(node *Node) bool {
	level := node.Attr("scriptlevel")
	return node.Name == "mstyle" && level != "" && level != "0"
}

// framed is whether a box holds a black line as wide as itself.
func framed(box *Node) bool {
	width := length(box, "width")
	if box.Name != "mpadded" || width <= 0 {
		return false
	}
	pieces := box.Elements()
	if len(pieces) == 1 && pieces[0].Name == "mrow" {
		pieces = pieces[0].Elements()
	}
	for _, piece := range pieces {
		parts := piece.Elements()
		if len(parts) == 1 && parts[0].Name == "mspace" && parts[0].Attr("mathbackground") == InkBlack &&
			math.Abs(length(parts[0], "width")-width) <= samePoints && length(parts[0], "height")+length(parts[0], "depth") < width {
			return true
		}
	}
	return false
}
