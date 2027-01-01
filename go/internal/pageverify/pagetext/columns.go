package pagetext

import (
	"cmp"
	"math"
	"slices"
)

// Whether two pictures of a page set in two columns stand one in each: they are two figures, no row, and the
// page, which has one column, sets one under the other (columns.rb). Told from the print alone: the middle of the
// page's text lies between them, few of the page's lines cross it, and none beside the pictures or just below (a
// caption of both).

const (
	// Words of one line stand on one baseline; a space of a line is narrower than the gap between columns.
	oneBaseline = 2.0
	columnGap   = 14.0
	// The share of a page's lines that may cross the middle: a title, a float over both columns.
	crossingShare = 0.1
	// So many lines from the pictures down tell alone how the page is set.
	enoughLines = 15
	// How far below two pictures (bp) a caption of both may stand.
	captionBelow = 60.0
	// Where this share of the document's lines has a word at one place across the page, the second column begins,
	// however near to it the first one ends.
	columnLines = 0.25
)

type columnPage struct {
	middle   float64
	lines    []float64
	crossing []float64
}

type columns struct {
	pages map[int][]PrintedWord
	// begins are the places across the page where a column begins.
	begins map[int]bool
}

func newColumns(words []PrintedWord) columns {
	found := columns{map[int][]PrintedWord{}, map[int]bool{}}
	lines, places := map[[2]int]bool{}, map[int]int{}
	for _, word := range words {
		if word.Decoration {
			continue
		}
		found.pages[word.Page] = append(found.pages[word.Page], word)
		lines[[2]int{word.Page, int(math.Round(word.Y))}] = true
		places[placeAcross(word)]++
	}
	for place, count := range places {
		found.begins[place] = float64(count) >= float64(columnLines*float64(len(lines)))
	}
	return found
}

func (c columns) apart(first, second picture) bool {
	words := c.pages[first.page]
	if len(words) == 0 {
		return false
	}
	page := readColumns(words, c.begins)
	left, right := first, second
	if right.left < left.left {
		left, right = right, left
	}
	if left.right > page.middle+columnGap || right.left < page.middle-columnGap {
		return false
	}
	top, bottom := min(first.top, second.top), max(first.bottom, second.bottom)+captionBelow
	return (few(page.crossing, page.lines) || beneath(page, top)) &&
		!slices.ContainsFunc(page.crossing, func(down float64) bool { return down >= top && down <= bottom })
}

func few(crossing, lines []float64) bool {
	return float64(len(crossing)) < float64(float64(len(lines))*crossingShare)
}

// beneath: a table over both columns at the head of a page has many of its lines; the text from the pictures down tells.
func beneath(page columnPage, top float64) bool {
	from := func(all []float64) []float64 {
		return slices.DeleteFunc(slices.Clone(all), func(down float64) bool { return down < top })
	}
	lines := from(page.lines)
	return len(lines) >= enoughLines && few(from(page.crossing), lines)
}

func readColumns(words []PrintedWord, begins map[int]bool) columnPage {
	low := slices.MinFunc(words, func(a, b PrintedWord) int { return cmp.Compare(a.X, b.X) }).X
	high := slices.MaxFunc(words, func(a, b PrintedWord) int { return cmp.Compare(a.Right, b.Right) }).Right
	found := columnPage{middle: float64((low + high) / 2.0)}
	sorted := slices.Clone(words)
	slices.SortStableFunc(sorted, func(a, b PrintedWord) int { return cmp.Compare(a.Y, b.Y) })
	start := 0
	for index := 1; index <= len(sorted); index++ {
		if index < len(sorted) && sorted[index].Y-sorted[index-1].Y <= oneBaseline {
			continue
		}
		line := slices.Clone(sorted[start:index])
		start = index
		down := line[0].Y
		found.lines = append(found.lines, down)
		if crosses(line, found.middle, begins) {
			found.crossing = append(found.crossing, down)
		}
	}
	return found
}

// crosses: a word lies over the middle, or two words of a line stand on either side no further apart than a space.
func crosses(line []PrintedWord, middle float64, begins map[int]bool) bool {
	slices.SortStableFunc(line, func(a, b PrintedWord) int { return cmp.Compare(a.X, b.X) })
	for index, word := range line {
		if word.X < middle && word.Right > middle {
			return true
		}
		if index > 0 && line[index-1].Right <= middle && middle <= word.X && word.X-line[index-1].Right < columnGap && !begins[placeAcross(word)] {
			return true
		}
	}
	return false
}

func placeAcross(word PrintedWord) int { return int(math.Round(word.X)) }
