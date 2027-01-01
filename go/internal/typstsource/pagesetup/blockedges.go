package pagesetup

import (
	"math"
	"slices"
)

// The text block's sides (SetupFromPages) were each page's outermost words. A paper whose displays run
// past the text on most pages then got a block as wide as its displays (papers2/0430: 467pt where
// LaTeX's lines are 432pt), and its heads were centred on that. LaTeX justifies its lines, so the block's
// side is where the lines of a page end: the outermost edge many of them share.

const (
	// sharedEdgeSlack is how far, in points, two lines' ends may stand apart and be one edge: a letter's
	// side bearing.
	sharedEdgeSlack = 1.0
	// sharedEdgeShare is the share of a page's lines (and minSharedEdge of them) that make an edge: in two
	// columns whose lines stand on different heights each column has half of the lines.
	sharedEdgeShare = 0.25
	minSharedEdge   = 6
	// minSideShift is the least distance in points the shared edge stands inside the outermost word to
	// replace it.
	minSideShift = 3.0
)

// pageSides is a page's text block's sides: its outermost words lo and hi, or the outermost edge that
// many of its lines share when that stands inside them and leaves a block of a plausible width.
func pageSides(page LayoutPage, lo, hi float64) (left, right float64) {
	lines := boxLines(page.Boxes)
	starts, ends := make([]float64, len(lines)), make([]float64, len(lines))
	for index, line := range lines {
		starts[index], ends[index] = -line[0], line[1]
	}
	left, right = lo, hi
	// At the right only justified text lines up, and minSharedEdge lines are enough on a short page with many
	// displays (papers2/0430: 6 of 26); at the left the lines of a list do too, so that edge takes the full share.
	share := float64(sharedEdgeShare * float64(len(lines)))
	need := max(minSharedEdge, int(math.Ceil(share)))
	needEnds := need
	if share < minSharedEdge+1 {
		needEnds = minSharedEdge
	}
	if edge, ok := sharedEdge(starts, need); ok && -edge-lo > minSideShift {
		left = -edge
	}
	if edge, ok := sharedEdge(ends, needEnds); ok && hi-edge > minSideShift {
		right = edge
	}
	if right-left < minTextWidthRatio*page.Width {
		return lo, hi
	}
	return left, right
}

// sharedEdge is the largest value that need of the values stand within sharedEdgeSlack below.
func sharedEdge(values []float64, need int) (float64, bool) {
	sorted := slices.Sorted(slices.Values(values))
	for last := len(sorted) - 1; last-need+1 >= 0; last-- {
		if sorted[last]-sorted[last-need+1] <= sharedEdgeSlack {
			return sorted[last], true
		}
	}
	return 0, false
}

// boxLines is the [left, right] extents of the page's visual lines: the boxes whose centres stand within
// half of a box's height of the line's first one.
func boxLines(boxes [][4]float64) [][2]float64 {
	sorted := slices.Clone(boxes)
	centre := func(box [4]float64) float64 { return float64((box[1] + box[3]) / 2) }
	slices.SortStableFunc(sorted, func(a, b [4]float64) int {
		switch ca, cb := centre(a), centre(b); {
		case ca < cb:
			return -1
		case ca > cb:
			return 1
		}
		return 0
	})
	lines := [][2]float64{}
	at, height := 0.0, 0.0
	for _, box := range sorted {
		if len(lines) == 0 || centre(box)-at > float64(height/2) {
			lines = append(lines, [2]float64{box[0], box[2]})
			at, height = centre(box), box[3]-box[1]
			continue
		}
		last := &lines[len(lines)-1]
		last[0], last[1] = min(last[0], box[0]), max(last[1], box[2])
	}
	return lines
}

// steadySides reports that at least half of the pages, and three, have both sides within minSideShift of
// the block's: a block TeX set off the page's middle (papers3/0662: 42pt left and 216pt right), not a
// measurement thrown off by a title page or a turned table.
func steadySides(minsX, maxsX []float64, left, right float64) bool {
	steady := 0
	for index := range minsX {
		if math.Abs(minsX[index]-left) <= minSideShift && math.Abs(maxsX[index]-right) <= minSideShift {
			steady++
		}
	}
	return steady >= 3 && steady*2 >= len(minsX)
}
