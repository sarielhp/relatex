package typsttables

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// spanPiece is one piece of a decomposed span: columns [start, end) of an
// original row, carried as a bottom stroke by the cell cellID (empty: a
// table.hline piece keeps the columns).
type spanPiece struct {
	start, end int
	cellID     string
}

// decompose splits the original span [start, end) at boundary row above+1
// over origRow's cells: a cell present in the row, ending at the boundary
// (rowspan 1) and lying wholly in the span carries its columns; every other
// column (a rowspan crossing, a partial cell, a padding column) is a hline
// piece. Adjacent hline pieces merge.
// spanSplit sweeps one decomposition, extending the open hline piece to
// each `to` (adjacent hline pieces merge into one).
type spanSplit struct {
	pieces []spanPiece
	cur    int
}

func (split *spanSplit) hline(to int) {
	if to <= split.cur {
		return
	}
	if last := len(split.pieces) - 1; last >= 0 && split.pieces[last].cellID == "" && split.pieces[last].end == split.cur {
		split.pieces[last].end = to
	} else {
		split.pieces = append(split.pieces, spanPiece{split.cur, to, ""})
	}
	split.cur = to
}

func (body *tableBody) decompose(origRow, start, end int) []spanPiece {
	split := &spanSplit{pieces: []spanPiece{}, cur: start}
	for _, cell := range body.cov.present[origRow] {
		if cell.end <= start || cell.start >= end {
			continue
		}
		lo, hi := max(cell.start, start), min(cell.end, end)
		if lo > split.cur {
			split.hline(lo)
		}
		if cell.rowspan == 1 && cell.id != "" && lo == cell.start && hi == cell.end {
			split.pieces = append(split.pieces, spanPiece{lo, hi, cell.id})
		} else {
			split.hline(hi)
		}
		split.cur = max(split.cur, hi)
	}
	for _, span := range body.cov.covered[origRow] {
		if span[1] <= start || span[0] >= end {
			continue
		}
		lo, hi := max(span[0], start), min(span[1], end)
		// Present cells above already claimed their columns; a covered piece
		// only fills what cur has not passed in order. Covered intervals
		// never overlap present cells of the same row.
		if hi <= split.cur {
			continue
		}
		if lo > split.cur {
			split.hline(lo)
		}
		split.hline(hi)
	}
	split.hline(end)
	return split.pieces
}

// bottomDummyFinal is the final row index of the bottom dummy row: the last
// inserted row at the last boundary.
func (body *tableBody) bottomDummyFinal() int {
	stack := body.hFake[body.origRows]
	index := body.origRows + body.rowShiftBelow(body.origRows) + len(stack) - 1
	return index
}

// layoutHorizontalRange maps a horizontal segment's fractional [start, end]
// over a cell's columns to the nearest cumulative column boundaries from the
// layout's actual column widths. Uniform edgeRange misaligns \cline/\cmidrule
// spans inside multi-column cells whose columns differ in width.
func layoutHorizontalRange(layout *tablemodel.Layout, column, colspan int, start, end float64) (int, int, bool) {
	widths := layout.ColumnWidths
	if len(widths) < column+colspan || colspan <= 0 {
		return 0, 0, false
	}
	prefix := make([]float64, colspan+1)
	for index := range colspan {
		prefix[index+1] = prefix[index] + spPoints(widths[column+index])
	}
	total := prefix[colspan]
	if total <= 0 {
		return 0, 0, false
	}
	nearest := func(target float64) int {
		best := 0
		bestDist := math.Abs(target - prefix[0])
		for index := 1; index <= colspan; index++ {
			if dist := math.Abs(target - prefix[index]); dist < bestDist {
				best, bestDist = index, dist
			}
		}
		return column + best
	}
	return nearest(float64(start * total)), nearest(float64(end * total)), true
}

// colShiftAtOrBelow is how many inserted columns stand at or before a boundary.
func (body *tableBody) colShiftAtOrBelow(boundary int) int {
	total := 0
	for at := range body.vFake {
		if at <= boundary {
			total++
		}
	}
	return total
}

// finalRuleStart maps a horizontal rule's original start column to its final
// column index, keeping a left-edge rule over an outer left double-rule gap
// while advancing an interior rule past a gap column at its start boundary.
func (body *tableBody) finalRuleStart(start int) int {
	if start == 0 {
		return 0
	}
	return start + body.colShiftAtOrBelow(start)
}

// finalRuleEnd maps a horizontal rule's original end column to its final
// column index, extending a right-edge rule over an outer right double-rule gap.
func (body *tableBody) finalRuleEnd(end int) int {
	shifted := end + body.colShiftBelow(end)
	if end == body.origCols {
		if _, ok := body.vFake[body.origCols]; ok {
			return shifted + 1
		}
	}
	return shifted
}

// pairDoubles joins the two lines of a double rule that arrive as two singles
// on one boundary: a vertical pair ("||" columns) always, and a horizontal
// pair (a bottom \hline\hline) where the layout did not merge it into one
// segment of style double. The lines stand apart by their offsets from the
// cell edge; the space between them is apart minus the halves of both lines. Two
// singles on opposite cell edges (the last rule of one fragment and the first
// of the next, both at the join) are no pair: close together they stay apart
// (typstTableBody separates them), never doubled. Each line keeps its own
// thickness (a source double's lines need not match).
func pairDoubles(rules []tableRule) []tableRule {
	rules = joinTouching(pairOverlappingVerticals(rules, true))
	used := make([]bool, len(rules))
	result := []tableRule{}
	for index, rule := range rules {
		if used[index] {
			continue
		}
		used[index] = true
		if rule.style == "double" || rule.trimStart > 0 || rule.trimEnd > 0 {
			result = append(result, rule)
			continue
		}
		result = append(result, pairWithPartner(rules, used, index))
	}
	return pairOverlappingVerticals(result, false)
}

// pairOverlappingVerticals splits and pairs vertical single rules that stand
// at the same column boundary as parallel lines of a double rule (||) over
// different row ranges (for example a single | in a header over || in body
// rows). Without splitting, pairCandidate rejects them because start/end
// differ, so both collapse onto one x coordinate. Lines with nothing between
// them (touching) are one thick line where both stand; they are joined first, for
// that line may be one of a double rule.
func pairOverlappingVerticals(rules []tableRule, touching bool) []tableRule {
	work := append([]tableRule(nil), rules...)
	for {
		first, second, gap, apart, ok := findOverlappingVertical(work, touching)
		if !ok {
			return work
		}
		pieces := splitVerticalDouble(work[first], work[second], apart, gap)
		next := make([]tableRule, 0, len(work)-2+len(pieces))
		for index, rule := range work {
			if index != first && index != second {
				next = append(next, rule)
			}
		}
		next = append(next, pieces...)
		work = next
	}
}

func findOverlappingVertical(rules []tableRule, touching bool) (first, second int, gap, apart float64, ok bool) {
	for i := range rules {
		for j := i + 1; j < len(rules); j++ {
			if g, a, match := overlappingVerticalPair(rules[i], rules[j]); match && (g <= touchingPT) == touching {
				return i, j, g, a, true
			}
		}
	}
	return 0, 0, 0, 0, false
}

func overlappingVerticalPair(a, b tableRule) (gap, apart float64, ok bool) {
	if a.axis != "vertical" || b.axis != "vertical" || a.style == "double" || b.style == "double" {
		return 0, 0, false
	}
	if a.y != b.y || a.color != b.color || a.trimStart != 0 || a.trimEnd != 0 || b.trimStart != 0 || b.trimEnd != 0 {
		return 0, 0, false
	}
	if math.Abs(a.thickness-b.thickness) > 0.5 || a.start >= b.end || b.start >= a.end {
		return 0, 0, false
	}
	apart = math.Abs(b.offset - a.offset)
	gap = round2(apart - float64((a.thickness+b.thickness)/2))
	if apart <= 0.05 || (gap > touchingPT && !pairsAsDouble(a, b, apart, gap)) {
		return 0, 0, false
	}
	return gap, apart, true
}

func splitVerticalDouble(a, b tableRule, apart, gap float64) []tableRule {
	lo, hi := max(a.start, b.start), min(a.end, b.end)
	left, right := a, b
	if b.offset < a.offset {
		left, right = b, a
	}
	double := left
	double.start, double.end = lo, hi
	double.style = "double"
	double.line, double.line2 = left.thickness, right.thickness
	double.gap = gap
	double.thickness = round2(apart + float64((left.thickness+right.thickness)/2))
	double.offset = 0
	touching := gap <= touchingPT
	if touching {
		// The | of the column before and the first one of a \multicolumn{2}{|c|}: one thick line in that row.
		double = joinedLine(left, right)
		double.start, double.end = lo, hi
	}
	pieces := []tableRule{double}
	appendRemain := func(rule tableRule, atRight bool) {
		if rule.start < lo {
			part := rule
			part.end = lo
			part.atRight = atRight
			pieces = append(pieces, part)
		}
		if rule.end > hi {
			part := rule
			part.start = hi
			part.atRight = atRight
			pieces = append(pieces, part)
		}
	}
	appendRemain(left, false)
	appendRemain(right, !touching)
	return pieces
}

// pairWithPartner is rules[index] after meeting the first later rule it pairs
// with (marked used): the doubled rule, or the rule itself where none pairs.
func pairWithPartner(rules []tableRule, used []bool, index int) tableRule {
	rule := rules[index]
	for other := index + 1; other < len(rules); other++ {
		candidate := rules[other]
		if used[other] || !pairCandidate(rule, candidate) {
			continue
		}
		apart := math.Abs(candidate.offset - rule.offset)
		gap := round2(apart - float64((rule.thickness+candidate.thickness)/2))
		// Lines that touch on opposite edges at a fragment join are no pair
		// (see above): both stand, separated by the collision row.
		if !pairsAsDouble(rule, candidate, apart, gap) {
			continue
		}
		used[other] = true
		rule.style = "double"
		rule.line = rule.thickness
		rule.line2 = candidate.thickness
		rule.gap = gap
		rule.thickness = round2(apart + float64((rule.thickness+candidate.thickness)/2))
		rule.offset = 0
		return rule
	}
	return rule
}

// touchingPT is the gap up to which two lines have nothing between them, in points.
const touchingPT = 0.03

// joinTouching makes one line of the lines on one edge that touch or cover each other. It comes before the pairing, for such a
// line may be one of a double rule: \hline\hline\hline with no space before the last one.
func joinTouching(rules []tableRule) []tableRule {
	joined := []tableRule{}
	for _, rule := range rules {
		at := slices.IndexFunc(joined, func(line tableRule) bool { return touch(line, rule) || touch(rule, line) })
		switch {
		case at < 0:
			joined = append(joined, rule)
		case joined[at].style == "double":
			joined[at] = thickerDouble(joined[at], rule)
		case rule.style == "double":
			joined[at] = thickerDouble(rule, joined[at])
		default:
			joined[at] = joinedLine(joined[at], rule)
		}
	}
	return joined
}

// touch reports a single line with nothing between it and line, a single or a double rule of the same place.
func touch(line, rule tableRule) bool {
	if rule.style == "double" || line.trimStart > 0 || line.trimEnd > 0 || (line.side != "" && line.side != rule.side) {
		return false
	}
	apart := math.Abs(rule.offset - line.offset)
	if line.style == "double" {
		beside := apart - float64((line.thickness+rule.thickness)/2)
		line.style, line.thickness = "", doubleLine(line)
		return pairCandidate(line, rule) && math.Abs(beside) <= touchingPT+0.001
	}
	return pairCandidate(line, rule) && apart-float64((line.thickness+rule.thickness)/2) <= touchingPT+0.001
}

// thickerDouble is a double rule with a line that touches it from outside: that one of its two lines is thicker.
func thickerDouble(double, rule tableRule) tableRule {
	first, second := doubleLine(double), double.line2
	if second == 0 {
		second = first
	}
	if rule.offset < double.offset {
		first = round2(first + rule.thickness)
	} else {
		second = round2(second + rule.thickness)
	}
	joined := joinedLine(double, rule)
	joined.line, joined.line2 = first, second
	return joined
}

// joinedLine is the one line two touching lines of a boundary make: \hline\hline with no space between them in a longtable,
// where each page's foot meets the rule after it.
func joinedLine(rule, other tableRule) tableRule {
	upper := min(rule.offset-float64(rule.thickness/2), other.offset-float64(other.thickness/2))
	lower := max(rule.offset+float64(rule.thickness/2), other.offset+float64(other.thickness/2))
	rule.thickness = round2(lower - upper)
	rule.offset = round2(float64((upper + lower) / 2))
	return rule
}

// pairCandidate reports whether candidate covers the same place as rule, with
// a like weight and color, and is itself an untrimmed single.
func pairCandidate(rule, candidate tableRule) bool {
	return candidate.axis == rule.axis && candidate.style != "double" &&
		candidate.y == rule.y && candidate.start == rule.start && candidate.end == rule.end &&
		candidate.color == rule.color && math.Abs(candidate.thickness-rule.thickness) <= 0.5 &&
		candidate.trimStart == 0 && candidate.trimEnd == 0
}

// pairsAsDouble reports whether two singles apart by apart, with gap between
// their lines, are the two lines of one double rule.
func pairsAsDouble(rule, candidate tableRule, apart, gap float64) bool {
	if apart > 4.5 || gap <= touchingPT {
		return false
	}
	return rule.side == "" || candidate.side == "" || rule.side == candidate.side || apart > 1.2
}
