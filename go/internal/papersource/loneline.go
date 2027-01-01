package papersource

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/reading"
)

// Paragraphs of one line whose place TeX's skips do not tell: fills around the words, and the last line of a box in a centred line.
const (
	loneMiddle = 0.5 // bp between the middle of the line and that of its column
	loneRoom   = 0.2 // of the column, free at each side
	oneEdge    = 1.0 // bp between two lines that begin at one edge
	offMiddle  = 8.0 // bp between the middles of two lines that are not centred on one axis
)

// aloneInMiddle is whether a paragraph is one line with \hfill at both sides, as the APPENDIX of aastex (papers5/1210): TeX's skips say
// nothing of it, so its place must be the middle of a column or of the whole text, far from both edges and with nothing beside it.
func aloneInMiddle(lines []flushLine, columns []reading.Extent) bool {
	if len(lines) != 1 || lines[0].skip != reading.SkipPlain || len(columns) == 0 {
		return false
	}
	line := lines[0]
	beside := slices.ContainsFunc(line.obstacles, func(box [4]float64) bool {
		return box[3] >= line.top-2 && box[1] <= line.bottom+2
	})
	return !beside && slices.ContainsFunc(append(slices.Clone(columns), reading.Hull(columns)), func(column reading.Extent) bool {
		room := loneRoom * (column.Right - column.Left)
		return math.Abs(line.left+line.right-column.Left-column.Right)/2 <= loneMiddle && line.left-column.Left >= room && column.Right-line.right >= room
	})
}

// ownSkips are the skips of the at-th paragraph read. The last glyph of a box in a centred line ends two lines, its own and the one around
// the box, and has the marks of both. A paragraph of one such line that begins at the edge of the one before it, on another axis, is plain:
// the index terms under the abstract of IEEEtran (papers4/0991).
func (r *lineReader) ownSkips(at int) []int {
	id := r.order[at]
	if !r.nested[id] || len(r.lines[id]) != 1 || at == 0 {
		return r.skips[id]
	}
	line, same := r.lines[id][0], 0
	for _, other := range r.lines[r.order[at-1]] {
		if math.Abs(other.Left-line.Left) <= oneEdge && math.Abs(middle(other)-middle(line)) >= offMiddle {
			same++
		}
	}
	if same < 2 {
		return r.skips[id]
	}
	return []int{reading.SkipPlain}
}

// marked is the set with the id in it.
func marked(set map[string]bool, id string) map[string]bool {
	if set == nil {
		set = map[string]bool{}
	}
	set[id] = true
	return set
}
