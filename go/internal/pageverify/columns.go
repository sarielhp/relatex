package pageverify

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

// The columns of the arrays between tall delimiters (columns.rb): cells over each other that print aligns at
// their middles, or at one side, are aligned there on the page.

const (
	// The space between two cells of a row, and the distance between two rows, in em.
	cellGap = 0.75
	rowStep = 0.9
	rowFar  = 3.2
	// Two cells are aligned where their edges, or their middles, differ by sameEdge at most; they are not
	// where they differ by offEdge.
	sameEdge = 0.09
	offEdge  = 0.32
)

var sideNames = []string{"left side", "right side", "middle"}

// openers and closers are the tall delimiters around an array; a bar is either.
var (
	openers = set("(", "[", "{")
	closers = set(")", "]", "}", "|")
)

type cell struct {
	pairs []pair
	// sides are the left and right edge and the middle in print.
	sides [3]float64
}

type row struct {
	page  int
	stand float64
	cells []cell
}

func columnFindings(pairs []pair) []fault {
	var found []fault
	for _, own := range arrays(pairs) {
		lines := rowsOf(own)
		var faults []fault
		for index := 0; index+1 < len(lines); index++ {
			faults = append(faults, below(lines[index], lines[index+1])...)
		}
		faults = distinct(faults)
		found = append(found, faults[:min(len(faults), 2)]...)
	}
	return found
}

// arrays is what stands between each opening tall delimiter and the closing one that fits it.
func arrays(pairs []pair) [][]pair {
	var open []int
	var found [][]pair
	for index, own := range pairs {
		inPrint := own[0]
		if !inPrint.delimiter() || inPrint.height() <= tallDelimiter {
			continue
		}
		switch {
		case openers[inPrint.Char] || (len(open) == 0 && inPrint.Char == "|"):
			open = append(open, index)
		case len(open) > 0 && closers[inPrint.Char]:
			start := open[len(open)-1]
			open = open[:len(open)-1]
			found = append(found, pairs[start+1:index])
		}
	}
	return found
}

// rowsOf is the rows of cells, from the top: what stands on one line in print, apart by cellGap.
func rowsOf(pairs []pair) []row {
	type place struct {
		page  int
		stand float64
	}
	letters := map[place][]pair{}
	for _, own := range pairs {
		inPrint, page := own[0], own[1]
		if inPrint.accent() || inPrint.Size <= 0.9 || page.Size <= 0.9 || inPrint.tall() || inPrint.delimiter() {
			continue
		}
		at := place{inPrint.Row, round(inPrint.stand(), 1)}
		letters[at] = append(letters[at], own)
	}
	var found []row
	for at, own := range letters {
		slices.SortStableFunc(own, func(a, b pair) int { return cmp.Compare(a[0].Left, b[0].Left) })
		found = append(found, row{at.page, at.stand, cellsOf(own)})
	}
	slices.SortFunc(found, func(a, b row) int { return cmp.Or(cmp.Compare(a.page, b.page), cmp.Compare(a.stand, b.stand)) })
	return found
}

func cellsOf(own []pair) []cell {
	var found []cell
	start := 0
	for index := 1; index <= len(own); index++ {
		if index < len(own) && own[index][0].Left-own[index-1][0].Right <= cellGap {
			continue
		}
		found = append(found, cell{own[start:index], edges(sideOf(own[start:index], 0))})
		start = index
	}
	return found
}

func edges(signs []*Sign) [3]float64 {
	left, right := signs[0].Left, signs[0].Right
	for _, sign := range signs {
		left, right = math.Min(left, sign.Left), math.Max(right, sign.Right)
	}
	return [3]float64{left, right, (left + right) / 2}
}

func below(one, other row) []fault {
	step := other.stand - one.stand
	if one.page != other.page || step < rowStep || step > rowFar || len(one.cells) != len(other.cells) {
		return nil
	}
	var found []fault
	for index, own := range one.cells {
		if wrong, ok := columnFault(own, other.cells[index]); ok {
			found = append(found, wrong)
		}
	}
	return found
}

func columnFault(over, under cell) (fault, bool) {
	inPrint := offsets(over.sides, under.sides)
	page := offsets(edges(sideOf(over.pairs, 1)), edges(sideOf(under.pairs, 1)))
	// Cells of one width are aligned everywhere: they say nothing.
	var aligned []int
	for side, offset := range inPrint {
		if offset <= sameEdge {
			aligned = append(aligned, side)
		}
	}
	least := min(page[0], page[1], page[2])
	if len(aligned) != 1 || page[aligned[0]] <= offEdge || least > sameEdge {
		return fault{}, false
	}
	return fault{kind: "column", text: fmt.Sprintf("«%s» stands under «%s» aligned at the %s in print, at the %s on the page",
		cellText(under), cellText(over), sideNames[aligned[0]], sideNames[slices.Index(page[:], least)])}, true
}

func offsets(one, other [3]float64) [3]float64 {
	return [3]float64{math.Abs(one[0] - other[0]), math.Abs(one[1] - other[1]), math.Abs(one[2] - other[2])}
}

func cellText(own cell) string {
	var text strings.Builder
	for _, part := range own.pairs[:min(len(own.pairs), 8)] {
		text.WriteString(part[0].Char)
	}
	return text.String()
}
