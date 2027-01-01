package typstmath

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// TeX centres an entry in its column, so an entry starts in the left half of the column's width, and the
// next column starts that width and the space between columns further on. columnTolerance allows for rounding.
const (
	columnTolerance = 1.0
	quad            = 10.0
)

// smallSpace is the space between the columns of amsmath's smallmatrix, five mu, and labelSpace that after the labels of
// a \bordermatrix: two points, the parenthesis and a thin space.
const (
	smallSpace = 2.7
	labelSpace = 12.4
)

// columnSpaces are the spaces there may be between two columns: twice an array's margin before its first column, or the
// \quad of plain TeX's matrix, which has none, or what stands after its labels; in an array whose first column is blank
// its margin is not seen, and the space is as wide as a \quad.
func columnSpaces(rows [][]gridEntry) []float64 {
	margin, small := leftMargin(rows), true
	for _, row := range rows {
		small = small && !slices.ContainsFunc(row, func(entry gridEntry) bool { return !entry.small })
	}
	switch {
	case diagram(rows): // its arrows bring the space beside them, and the columns touch
		return []float64{quad, labelSpace, 0}
	case margin >= columnTolerance:
		return []float64{2 * margin, quad}
	case small:
		return []float64{quad, smallSpace}
	}
	return []float64{quad, labelSpace}
}

// diagram tells whether the rows are a commutative diagram of amscd: one holds an arrow or an equals sign of a length of its own, and
// another nothing but upright arrows and lines.
func diagram(rows [][]gridEntry) bool {
	level := slices.ContainsFunc(rows, func(row []gridEntry) bool {
		return slices.ContainsFunc(row, func(entry gridEntry) bool { return entry.drawn > 0 })
	})
	return level && slices.ContainsFunc(rows, func(row []gridEntry) bool {
		return !slices.ContainsFunc(row, func(entry gridEntry) bool { return !strings.ContainsAny(entry.content, "↓↑‖∥") })
	})
}

// leftMargin is where the first entry of rows starts.
func leftMargin(rows [][]gridEntry) float64 {
	margin := math.Inf(1)
	for _, row := range rows {
		margin = min(margin, row[0].lspace)
	}
	return margin
}

type columnEntry struct {
	lspace, widest, number float64
	row                    int
}

// columnStarts are the starts of the fewest columns that hold every entry where TeX put it, one entry of a
// row in a column; width is the stack's and space what stands between two columns. An entry between two columns makes
// one of its own: the 1 of (a b / 1 / c d) with blank corners is in the middle column (papers3/0765). None when no
// columns fit.
func columnStarts(rows [][]gridEntry, width, space float64) []float64 {
	entries := []columnEntry{}
	for at, row := range rows {
		for _, entry := range row {
			entries = append(entries, columnEntry{lspace: entry.lspace, widest: entry.widest, number: entry.number, row: at})
		}
	}
	if len(entries) == 0 {
		return nil
	}
	slices.SortStableFunc(entries, func(a, b columnEntry) int { return cmp.Compare(a.lspace, b.lspace) })
	// An array's margin is after its last column too; a matrix without margins ends with that column.
	after := space
	if entries[0].lspace >= columnTolerance {
		after = space / 2
	}
	// fewest[i] is the least number of columns for entries[i:], and end[i] where its first column stops.
	fewest, end := make([]int, len(entries)+1), make([]int, len(entries))
	for first := len(entries) - 1; first >= 0; first-- {
		fewest[first], end[first] = len(entries)+1, first
		taken := map[int]bool{}
		for past := first + 1; past <= len(entries) && !taken[entries[past-1].row]; past++ {
			taken[entries[past-1].row] = true
			next := width + after
			if past < len(entries) {
				next = entries[past].lspace
			}
			if fewest[past]+1 < fewest[first] && columnHolds(entries[first:past], next-space) {
				fewest[first], end[first] = fewest[past]+1, past
			}
		}
	}
	if fewest[0] > len(entries) {
		return nil
	}
	starts := []float64{}
	for first := 0; first < len(entries); first = end[first] {
		starts = append(starts, entries[first].lspace)
	}
	return starts
}

// fractionSpace is what TeX leaves on both sides of a fraction (\nulldelimiterspace): one that is as wide as its column
// starts that much further right.
const fractionSpace = 1.2

// columnHolds reports whether the entries, sorted, can share a column that ends at stop. A column is as wide
// as its widest entry, one that starts it, so the glyphs of that entry must be able to fill it: a
// diagonal's entries are not one column (papers3/0596: (g / g^-T) with blank corners). A column of numbers may be set
// flush right, and its narrower entries start in the right half too (papers5/1307).
func columnHolds(column []columnEntry, stop float64) bool {
	start, widest := column[0].lspace, 0.0
	for _, entry := range column {
		if entry.lspace-start <= columnTolerance+fractionSpace {
			widest = max(widest, entry.widest)
		}
	}
	room, spread := stop-start, column[len(column)-1].lspace-start
	// Entries that start together need no centring, and a blank column beside them widens their room.
	if spread <= columnTolerance {
		return room > -columnTolerance
	}
	if room <= -columnTolerance || room > widest {
		return false
	}
	return spread <= float64(max(room, 0)/2)+columnTolerance || spread <= room+columnTolerance && flushRight(column)
}
