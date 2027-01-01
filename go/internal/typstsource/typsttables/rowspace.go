package typsttables

import (
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
)

// rowSpace is the space LaTeX left above and below a row, in points: between the row and the rule next to it, or to
// the row before where no rule stands between them (booktabs' \aboverulesep and \belowrulesep, \addlinespace,
// \noalign{\vspace}). Without it the rules of a booktabs table ran through its text (papers4/0976 Table I).
type rowSpace struct {
	above, below float64
	overlap      float64 // how far the next row starts above this one's end (\[-12pt])
}

const (
	// ruleReachPT is how far above a fragment's first row, or below its last, a rule still belongs to it.
	ruleReachPT = 15.0
	// thinRulePT is the height past which a painted rule is a fill, no line between rows.
	thinRulePT = 3.0
	// placeSlackPT is how far a rule may stand inside the row next to it: LaTeX sets \hline on the row's edge.
	placeSlackPT = 0.75
)

// printed is one row, or one rule, of a table's native fragment: where it starts and ends on its page, in points.
type printed struct {
	row         int
	top, bottom float64
}

// recordedRowSpaces is every row's space, by the first place where LaTeX printed the row; empty when the model has no
// native record.
func recordedRowSpaces(grid *paperdoc.Grid) map[int]rowSpace {
	spaces := map[int]rowSpace{}
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		rows, lines := printedRows(fragment), printedLines(fragment)
		for index, row := range rows {
			if _, known := spaces[row.row]; known {
				continue
			}
			spaces[row.row] = spaceOf(rows, lines, index)
		}
	}
	return spaces
}

// spaceOf is the space round one printed row of a fragment. The space between two rows with no line between them is
// the lower one's.
func spaceOf(rows, lines []printed, index int) rowSpace {
	row := rows[index]
	from, to := row.top-ruleReachPT, row.bottom+ruleReachPT
	space := rowSpace{}
	if index > 0 {
		from = rows[index-1].bottom
		space.above = max(row.top-from, 0)
	}
	if index+1 < len(rows) {
		to = rows[index+1].top
		space.overlap = max(row.bottom-to, 0)
	}
	if _, bottom, ok := linesBetween(lines, from, row.top); ok {
		space.above = max(row.top-bottom, 0)
	}
	if top, _, ok := linesBetween(lines, row.bottom, to); ok {
		space.below = max(top-row.bottom, 0)
	}
	return rowSpace{above: round2(space.above), below: round2(space.below), overlap: round2(space.overlap)}
}

// linesBetween is the extent of the lines printed between two heights of a page.
func linesBetween(lines []printed, from, to float64) (top, bottom float64, ok bool) {
	for _, line := range lines {
		if line.top < from-placeSlackPT || line.bottom > to+placeSlackPT {
			continue
		}
		if !ok {
			top, bottom, ok = line.top, line.bottom, true
		}
		top, bottom = min(top, line.top), max(bottom, line.bottom)
	}
	return top, bottom, ok
}

// printedPlaces is where the rows of the table's first fragment stand on their page.
func printedPlaces(grid *paperdoc.Grid) map[int]printed {
	places := map[int]printed{}
	fragments, _ := grid.Extra["native_fragments"].([]any)
	if len(fragments) == 0 {
		return places
	}
	fragment, _ := fragments[0].(map[string]any)
	for _, row := range printedRows(fragment) {
		if _, known := places[row.row]; !known {
			places[row.row] = row
		}
	}
	return places
}

// printedHeights is where the page shows two horizontal lines, each at its offset from the edge of the row it is
// recorded with.
func printedHeights(upper, lower tableRule, places map[int]printed) (from, to float64, known bool) {
	from, first := printedHeight(upper, places)
	to, second := printedHeight(lower, places)
	return from, to, first && second
}

func printedHeight(rule tableRule, places map[int]printed) (float64, bool) {
	if rule.side == "top" {
		row, known := places[rule.y]
		return row.top + rule.offset, known
	}
	row, known := places[rule.y-1]
	return row.bottom + rule.offset, known && rule.side == "bottom"
}

// printedRows is a fragment's rows from top to bottom, without the lines \noalign put between them.
func printedRows(fragment map[string]any) []printed {
	rows := []printed{}
	list, _ := fragment["rows"].([]any)
	for _, raw := range list {
		native, _ := raw.(map[string]any)
		origin, _ := native["origin_sp"].([]any)
		if noalign, _ := native["noalign"].(bool); noalign || len(origin) != 2 || native["row"] == nil {
			continue
		}
		top := spPoints(origin[1])
		rows = append(rows, printed{row: int(rubynum.Float(native["row"])), top: top, bottom: top + spPoints(native["height"]) + spPoints(native["depth"])})
	}
	slices.SortStableFunc(rows, func(a, b printed) int { return compareHeights(a.top, b.top) })
	return rows
}

// deepened gives a row none of whose cells records a depth the height and depth of the row itself: tabularray's cells are
// boxes on the baseline, and without the row's depth the rule below ran through its text (papers6/0290 Table 13).
func deepened(rows map[int]rowMetrics, grid *paperdoc.Grid) map[int]rowMetrics {
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		list, _ := fragment["rows"].([]any)
		for _, item := range list {
			native, _ := item.(map[string]any)
			if noalign, _ := native["noalign"].(bool); noalign || native["row"] == nil {
				continue
			}
			row, height, depth := int(rubynum.Float(native["row"])), spPoints(native["height"]), spPoints(native["depth"])
			metrics, known := rows[row]
			if known && metrics.depth <= 0 && depth > 0 && height >= metrics.height && depth <= height {
				rows[row] = rowMetrics{height: height, depth: depth, total: height + depth}
			}
		}
	}
	return rows
}

// printedLines is a fragment's horizontal lines: no fill behind a cell, no rule of a formula or of a cell's text.
func printedLines(fragment map[string]any) []printed {
	lines := []printed{}
	list, _ := fragment["rules"].([]any)
	for _, raw := range list {
		rule, _ := raw.(map[string]any)
		rect, _ := rule["rect_sp"].([]any)
		math, _ := rule["math"].(bool)
		if inRow, _ := rule["in_row"].(bool); math || inRow || len(rect) != 4 {
			continue
		}
		top, width, height := spPoints(rect[1]), spPoints(rect[2]), spPoints(rect[3])
		if height <= thinRulePT && width > height {
			lines = append(lines, printed{top: top, bottom: top + height})
		}
	}
	return lines
}

func compareHeights(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
