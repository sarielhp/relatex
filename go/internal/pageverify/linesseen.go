package pageverify

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
)

// The lines as they are seen, and the signs next to each (lines.rb: whole and beside).

// whole makes pieces that touch one line, and drops the pieces of a brace.
func whole(lines []Line, signs []*Sign, join float64) []Line {
	var braces []*Sign
	for _, sign := range signs {
		if sign.Char == brace {
			braces = append(braces, sign)
		}
	}
	var kept []Line
	for _, line := range lines {
		if line.length() >= shortLine && !ofBrace(line, braces) {
			kept = append(kept, line)
		}
	}
	var across, upright []Line
	for _, line := range inside(kept, signs) {
		if line.across() {
			across = append(across, line)
			continue
		}
		upright = append(upright, line)
	}
	return append(joinedLines(across, false, join), joinedLines(bridged(upright, across), true, join)...)
}

// bridged lets an upright line that ends at a line across it continue on its other side.
func bridged(upright, across []Line) []Line {
	found := slices.Clone(upright)
	for index, line := range found {
		at := slices.IndexFunc(across, func(other Line) bool {
			return other.Row == line.Row && line.x() >= other.Left && line.x() <= other.Right && math.Abs(other.Top-line.Bottom) < lineTouch
		})
		if at >= 0 {
			found[index].Bottom = across[at].Bottom
		}
	}
	return found
}

func ofBrace(line Line, braces []*Sign) bool {
	for _, own := range braces {
		if line.y() >= own.Top-0.1 && line.y() <= own.Bottom+0.1 && line.x() >= own.Left && line.x() <= own.Right {
			return true
		}
	}
	return false
}

// inside drops the lines beside all signs, which may be the table's; what touches a line of the formula, as
// the sides of a frame do, is the formula's.
func inside(lines []Line, signs []*Sign) []Line {
	ends := map[int][2]float64{}
	for _, sign := range signs {
		own, ok := ends[sign.Row]
		if !ok {
			own = [2]float64{sign.centre(), sign.centre()}
		}
		ends[sign.Row] = [2]float64{math.Min(own[0], sign.centre()), math.Max(own[1], sign.centre())}
	}
	var within, apart []Line
	for _, line := range lines {
		if own, ok := ends[line.Row]; ok && line.Right > own[0] && line.Left < own[1] {
			within = append(within, line)
			continue
		}
		apart = append(apart, line)
	}
	count := len(within)
	for _, line := range apart {
		if slices.ContainsFunc(within[:count], func(other Line) bool { return touch(line, other) }) {
			within = append(within, line)
		}
	}
	return within
}

func touch(one, other Line) bool {
	return one.Row == other.Row && one.Left <= other.Right+lineJoin && other.Left <= one.Right+lineJoin &&
		one.Top <= other.Bottom+lineJoin && other.Top <= one.Bottom+lineJoin
}

// joinedLines joins the lines on one height, or over each other when upright, that go on where the one before ends.
func joinedLines(lines []Line, upright bool, join float64) []Line {
	place := Line.y
	first, last := func(l *Line) *float64 { return &l.Left }, func(l *Line) *float64 { return &l.Right }
	if upright {
		place = Line.x
		first, last = func(l *Line) *float64 { return &l.Top }, func(l *Line) *float64 { return &l.Bottom }
	}
	sorted := slices.Clone(lines)
	slices.SortStableFunc(sorted, func(a, b Line) int { return cmp.Or(cmp.Compare(a.Row, b.Row), cmp.Compare(place(a), place(b))) })
	var found []Line
	start := 0
	for index := 1; index <= len(sorted); index++ {
		if index < len(sorted) && sorted[index].Row == sorted[index-1].Row && place(sorted[index])-place(sorted[index-1]) <= lineLevel {
			continue
		}
		level := sorted[start:index]
		start = index
		slices.SortStableFunc(level, func(a, b Line) int { return cmp.Compare(*first(&a), *first(&b)) })
		from := len(found)
		for _, line := range level {
			if len(found) > from && *first(&line) <= *last(&found[len(found)-1])+join {
				before := last(&found[len(found)-1])
				*before = math.Max(*before, *last(&line))
				continue
			}
			found = append(found, line)
		}
	}
	return found
}

// placed is a sign and its place in the pairs.
type placed struct {
	sign  *Sign
	index int
}

// distance is how far a sign is from a line.
type distance struct {
	away  float64
	index int
}

func beside(lines []Line, signs []*Sign) []besides {
	sorted := make([]placed, len(signs))
	for index, sign := range signs {
		sorted[index] = placed{sign, index}
	}
	slices.SortStableFunc(sorted, func(a, b placed) int { return cmp.Compare(a.sign.centre(), b.sign.centre()) })
	found := make([]besides, len(lines))
	for index, line := range lines {
		if line.across() {
			found[index] = near(line, between(sorted, line))
			continue
		}
		found[index] = sidesOf(line, signs)
	}
	return found
}

// lineEdge is how far beyond the end of a line the middle of a sign beside it may lie: a macron is no wider
// than its letter.
const lineEdge = 0.08

func between(sorted []placed, line Line) []placed {
	first, _ := slices.BinarySearchFunc(sorted, line.Left-lineEdge, func(own placed, left float64) int {
		if own.sign.centre() >= left {
			return 1
		}
		return -1
	})
	last := first
	for last < len(sorted) && sorted[last].sign.centre() <= line.Right+lineEdge {
		last++
	}
	return sorted[first:last]
}

func near(line Line, signs []placed) besides {
	if struck := struckBy(line, signs); struck != nil {
		return struck
	}
	var over, under []distance
	for _, own := range signs {
		if own.sign.Row != line.Row {
			continue
		}
		if own.sign.middle() < line.y() {
			over = append(over, distance{math.Max(line.y()-own.sign.Bottom, 0), own.index})
			continue
		}
		under = append(under, distance{math.Max(own.sign.Top-line.y(), 0), own.index})
	}
	sortAway(over)
	sortAway(under)
	switch {
	case len(over) > 0 && (len(under) == 0 || under[0].away-over[0].away > lineFar):
		return closest(over, 0)
	case len(over) == 0 || (len(under) > 0 && over[0].away-under[0].away > lineFar):
		return closest(under, 1)
	}
	return append(closest(over, 0), closest(under, 1)...)
}

// struckBy are the signs a line runs through that strikes them out, nil for any other line. It crosses a letter or a digit near its middle, and
// which of them have their middle a little over it is chance: each stands on both sides of the line.
func struckBy(line Line, signs []placed) besides {
	const nearMiddle, level = 0.3, 0.3
	letter := slices.ContainsFunc(signs, func(own placed) bool {
		return own.sign.Row == line.Row && strings.ContainsFunc(own.sign.Char, func(char rune) bool { return unicode.IsLetter(char) || unicode.IsDigit(char) }) &&
			math.Abs(line.y()-own.sign.middle()) < nearMiddle*(own.sign.Bottom-own.sign.Top)
	})
	if !letter {
		return nil
	}
	var found besides
	for _, own := range signs {
		if own.sign.Row == line.Row && line.y() > own.sign.Top-level && line.y() < own.sign.Bottom+level {
			found = append(found, own.index*2, own.index*2+1)
		}
	}
	return found
}

// throughSigns is whether a line runs through the signs beside it.
func (b besides) throughSigns() bool {
	return slices.ContainsFunc(b, func(sign int) bool { return slices.Contains(b, sign^1) })
}

func sidesOf(line Line, signs []*Sign) besides {
	var left, right []distance
	for index, sign := range signs {
		if sign.Row != line.Row || sign.middle() < line.Top || sign.middle() > line.Bottom {
			continue
		}
		if sign.centre() < line.x() {
			left = append(left, distance{math.Max(line.x()-sign.Right, 0), index})
			continue
		}
		right = append(right, distance{math.Max(sign.Left-line.x(), 0), index})
	}
	sortAway(left)
	sortAway(right)
	return append(closest(left, 0), closest(right, 1)...)
}

func sortAway(found []distance) {
	slices.SortFunc(found, func(a, b distance) int { return cmp.Or(cmp.Compare(a.away, b.away), cmp.Compare(a.index, b.index)) })
}

func closest(away []distance, side int) besides {
	if len(away) == 0 || away[0].away > lineReach {
		return nil
	}
	var found besides
	for _, own := range away {
		if own.away > away[0].away+lineNext {
			break
		}
		found = append(found, own.index*2+side)
	}
	return found
}
