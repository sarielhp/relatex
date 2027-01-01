package pageverify

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// The distances of the lines of a formula (distances.rb): two lines printed under each other are as far apart on
// the page, whatever they are lines of, an array, a display or a fraction.

const (
	// Which printed distances are compared, in em; lines nearer than the first are signs of one line.
	distanceNear = 0.9
	distanceFar  = 9.0
	// The page sets lines as far apart as print, but for a fifth; a finding is beyond these, and by more than
	// distanceLeast em.
	distanceCloser = 0.72
	distanceWider  = 1.45
	distanceLeast  = 0.45
	// Two printed lines that the page sets on one: a line break of print.
	oneLine = 0.3
)

type textLine struct {
	row         int
	stand, page float64
	pairs       []pair
}

func distanceFindings(pairs []pair) []fault {
	lines := textLines(pairs)
	var found []fault
	for index := 0; index+1 < len(lines) && len(found) < 2; index++ {
		one, other := lines[index], lines[index+1]
		inPrint, page := other.stand-one.stand, other.page-one.page
		if one.row != other.row || inPrint < distanceNear || inPrint > distanceFar || page <= oneLine || math.Abs(page-inPrint) <= distanceLeast {
			continue
		}
		if ratio := page / inPrint; ratio >= distanceCloser && ratio <= distanceWider {
			continue
		}
		found = append(found, fault{kind: "rows", text: "«" + lineStart(other) + "» is printed " + number(round(inPrint, 2)) +
			" em under «" + lineStart(one) + "», on the page " + number(round(page, 2)) + " em"})
	}
	return found
}

// textLines are the lines of letters, from the top. A hat, which Unicode calls a letter, stands on none: over two capitals at different
// heights it is elsewhere in each font (papers4/1026).
func textLines(pairs []pair) []textLine {
	type place struct {
		row   int
		stand float64
	}
	letters := map[place][]pair{}
	for _, own := range pairs {
		inPrint, page := own[0], own[1]
		if inPrint.letter() && !inPrint.accent() && !inPrint.tall() && inPrint.Size > 0.9 && page.Size > 0.9 {
			at := place{inPrint.Row, round(inPrint.stand(), 1)}
			letters[at] = append(letters[at], own)
		}
	}
	var found []textLine
	for at, own := range letters {
		var stands []float64
		for _, one := range own {
			stands = append(stands, one[1].stand())
		}
		slices.Sort(stands)
		found = append(found, textLine{at.row, at.stand, stands[len(stands)/2], own})
	}
	slices.SortFunc(found, func(a, b textLine) int { return cmp.Or(cmp.Compare(a.row, b.row), cmp.Compare(a.stand, b.stand)) })
	return found
}

func lineStart(line textLine) string {
	var found []string
	for _, own := range line.pairs[:min(len(line.pairs), 8)] {
		found = append(found, own[0].Char)
	}
	return strings.Join(found, "")
}
