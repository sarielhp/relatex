package typstmath

import (
	"math"
	"slices"
	"strings"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// An array says how each of its columns is aligned (\begin{array}{c|rrr}), and the MathML of a stack only where each
// entry starts. Entries of different widths that start together are flush left; where the start of a number moves by
// the whole of what it is narrower than another they are flush right, where by half of it they are centred.

// columnAlign is how the entries of a column are aligned.
type columnAlign int

const (
	alignCentre columnAlign = iota
	alignLeft
	alignRight
)

// The widths of a digit, a sign and a point of TeX's fonts at ten points.
const (
	digitWidth = 5.0
	signWidth  = 7.78
	pointWidth = 2.78
)

// The start of a number flush right moves by between leastShift and mostShift of what it is narrower than another by
// digitWidth: a font of 8 points to one of 14. A centred one moves by half, which stays below. sameStart allows for
// rounding.
const (
	leastShift = 0.72
	mostShift  = 1.4
	sameStart  = 0.3
)

// numberWidth is about how wide a number is at ten points, with its sign; zero for anything else.
func numberWidth(text string) float64 {
	width, digits := 0.0, 0
	for at, char := range text {
		switch {
		case char >= '0' && char <= '9':
			width += digitWidth
			digits++
		case at == 0 && strings.ContainsRune("+-−±", char):
			width += signWidth
		case char == '.':
			width += pointWidth
		default:
			return 0
		}
	}
	if digits == 0 {
		return 0
	}
	return width
}

// flushRight reports whether the numbers among the entries of a column end together, two of different widths at least;
// an entry that is no number has to start left of that end.
func flushRight(column []columnEntry) bool {
	base := columnEntry{}
	for _, entry := range column {
		if entry.number > base.number {
			base = entry
		}
	}
	shifted := false
	for _, entry := range column {
		shift, narrower := entry.lspace-base.lspace, base.number-entry.number
		if entry.number == 0 {
			if shift > mostShift*base.number {
				return false
			}
			continue
		}
		if shift < float64(leastShift*narrower)-sameStart || shift > float64(mostShift*narrower)+sameStart {
			return false
		}
		shifted = shifted || narrower > 0
	}
	return shifted
}

// columnAligns are the alignments of the columns that start at starts, as far as the entries show them: a column whose
// entries all start together without one being longer than another is as well centred.
func columnAligns(rows [][]gridEntry, starts []float64) []columnAlign {
	columns := make([][]gridEntry, len(starts))
	for _, row := range rows {
		for _, entry := range row {
			at := columnAt(starts, entry)
			columns[at] = append(columns[at], entry)
		}
	}
	aligns := make([]columnAlign, len(starts))
	for at, column := range columns {
		aligns[at] = alignmentOf(column)
	}
	return aligns
}

// longer is how many characters more than another an entry has that is surely wider.
const longer = 2

func alignmentOf(column []gridEntry) columnAlign {
	first, last := math.Inf(1), math.Inf(-1)
	shortest, longest := math.MaxInt, 0
	numbers := make([]columnEntry, len(column))
	for at, entry := range column {
		if strings.Contains(entry.text, "&") {
			return alignCentre // its own alignment points are in the way
		}
		first, last = min(first, entry.lspace), max(last, entry.lspace)
		size := strtext.Size(entry.content)
		shortest, longest = min(shortest, size), max(longest, size)
		numbers[at] = columnEntry{lspace: entry.lspace, number: entry.number}
	}
	switch {
	case last-first < sameStart && longest-shortest >= longer:
		return alignLeft
	case flushRight(numbers):
		return alignRight
	}
	return alignCentre
}

// alignedCells are the cells of a row with the alignment points that set them flush left or right in a mat, whose
// columns are centred.
func (g placedGrid) alignedCells(cells []string) []string {
	aligned := slices.Clone(cells)
	for at, align := range g.aligns {
		switch {
		case cells[at] == `""`:
		case align == alignLeft:
			aligned[at] = "& " + cells[at]
		case align == alignRight:
			aligned[at] = cells[at] + " &"
		}
	}
	return aligned
}

// alignment is the align argument of a grid with these columns.
func (g placedGrid) alignment() string {
	names := [...]string{alignCentre: "center", alignLeft: "left", alignRight: "right"}
	if !slices.ContainsFunc(g.aligns, func(align columnAlign) bool { return align != alignCentre }) {
		return "center + horizon"
	}
	columns := make([]string, len(g.aligns))
	for at, align := range g.aligns {
		columns[at] = names[align] + " + horizon"
	}
	return "(" + strings.Join(columns, ", ") + ",)"
}
