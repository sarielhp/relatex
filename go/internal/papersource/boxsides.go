package papersource

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A box with a bar on its left and on its right alone, \hbox{\vrule\vbox{…}\vrule} around the displays of a table of examples (amsldoc's
// eqxample, books/0001): TeX's record has the bars as the first and the last box of one line and the displays between them, so the text had
// two loose bars, one above the displays and one below. The bars are the sides of a box around the displays.

// mostSided is the most blocks that such a box holds.
const mostSided = 12

// drawSides gives the blocks between two such bars their box, in place of the bars.
func (s *Source) drawSides(document *paperdoc.Document) {
	ids := make([]string, 0, len(document.Nodes))
	for id, node := range document.Nodes {
		if node != nil && len(node.Children) > 2 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	removed, number := map[string]bool{}, int64(0)
	for _, id := range ids {
		children := document.Nodes[id].Children
		for at := 0; at < len(children); at++ {
			bar := loneBar(document.Nodes[children[at]])
			end := otherSide(document, children, at, bar)
			if end == 0 {
				continue
			}
			number++
			for _, block := range children[at+1 : end] {
				document.Nodes[block].Panel = &paperdoc.Panel{Number: number, Line: barColor(bar), LinePt: math.Round(float64(*bar.WidthSP)/65536*100) / 100, Sides: true}
			}
			removed[children[at]], removed[children[end]] = true, true
			at = end
		}
	}
	dropBlocks(document, removed)
}

// otherSide is the place of the bar that ends the box a bar begins, 0 for none: it has the same size and stands in the same line of TeX, and
// there is a display between the two and no other bar.
func otherSide(document *paperdoc.Document, children []string, at int, bar *paperdoc.Span) int {
	if bar == nil {
		return 0
	}
	line, display := flowOf(document.Nodes[children[at]]), false
	for next := at + 1; next < min(at+mostSided+2, len(children)); next++ {
		node := document.Nodes[children[next]]
		if other := loneBar(node); other != nil {
			if display && sameBar(bar, other) && sameFlowItems(flowOf(node), line) {
				return next
			}
			return 0
		}
		if node == nil || node.Panel != nil || node.Type != "display_math" && node.Type != "paragraph" {
			return 0
		}
		display = display || node.Type == "display_math"
	}
	return 0
}

// loneBar is the upright rule that is all of a paragraph.
func loneBar(node *paperdoc.Node) *paperdoc.Span {
	if node == nil || !uprightRules(node) {
		return nil
	}
	if at := marks(node); len(at) == 1 {
		return node.Content[at[0]]
	}
	return nil
}

func sameBar(one, other *paperdoc.Span) bool {
	return *one.WidthSP == *other.WidthSP && *one.HeightSP == *other.HeightSP && *one.DepthSP == *other.DepthSP && barColor(one) == barColor(other)
}

func barColor(bar *paperdoc.Span) string {
	if bar.Color == nil {
		return "#000000"
	}
	return *bar.Color
}
