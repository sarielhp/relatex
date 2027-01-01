package pageverify

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// The printed lines that TeX squeezed (TeXbook, chapter 12): when a line is too wide, the spaces of all its words and of all its binary signs shrink
// by the same share, those of a sign to nothing. Only what stands in a box of its own on the line (\left ... \right, a fraction) keeps its room.
// Two facts of print tell such a line: its words stand nearer than the font has them, or it is a display that fills the whole width of the text, or
// sticks out of it at the right, which TeX lets happen only when nothing is left to shrink.

const (
	// squeezedWords is how much of the font's own word space is left at most in a squeezed line: TeX gives up a third of it at most.
	squeezedWords = 0.8
	// fewSpaces say nothing of a font, and lineSpaces nothing of a line.
	fewSpaces  = 30
	lineSpaces = 2
	// wordNear and wordFar are the least and the most space between two words, in ems.
	wordNear, wordFar = 0.1, 0.8
	// lineLeft is how much of the width a display may leave free at its sides together, in ems.
	lineLeft = 1.0
	// stickingOut is how far a line stands beyond the text at least, in ems, to be too wide for it.
	stickingOut = 0.5
	// fewLines say nothing of the width of the text.
	fewLines = 20
)

// fontOf is a font at a size, in tenths of a bp.
type fontOf struct {
	name string
	size int
}

// printedRow is a line of print: its spaces between words by font, in ems, and its sides in bp.
type printedRow struct {
	page        int
	line        float64
	spaces      map[fontOf][]float64
	left, right float64
	size        float64
}

// linesOfPrint are the lines of a page.
func linesOfPrint(glyphs []glyph) []printedRow {
	sorted := slices.Clone(glyphs)
	slices.SortStableFunc(sorted, func(a, b glyph) int {
		return cmp.Or(cmp.Compare(rowPlace(a.Line), rowPlace(b.Line)), cmp.Compare(a.Left, b.Left))
	})
	var rows []printedRow
	for index, own := range sorted {
		if index == 0 || rowPlace(sorted[index-1].Line) != rowPlace(own.Line) {
			rows = append(rows, printedRow{page: own.Page, line: rowPlace(own.Line), spaces: map[fontOf][]float64{}, left: own.Left, right: own.Right, size: own.Size})
			continue
		}
		row, before := &rows[len(rows)-1], sorted[index-1]
		row.right, row.size = max(row.right, own.Right), max(row.size, own.Size)
		space := (own.Left - before.Right) / own.Size
		if space > wordNear && space < wordFar && before.formula+own.formula == 0 && before.Font == own.Font && letter(before.Text) && letter(own.Text) {
			font := fontOf{own.Font, int(math.Round(10 * own.Size))}
			row.spaces[font] = append(row.spaces[font], space)
		}
	}
	return rows
}

func rowPlace(line float64) float64 { return round(line, 1) }

// squeeze is how a line shows that TeX squeezed it.
type squeeze uint8

const (
	// nearWords: its words stand nearer than the font has them.
	nearWords squeeze = 1 << iota
	// wholeWidth: it has no two words, and fills the width of the text.
	wholeWidth
)

// markSqueezed notes on the glyphs of the formulas what the lines of the document say of theirs.
func markSqueezed(found map[int]*PrintedFormula, rows []printedRow) {
	type place struct {
		page int
		line float64
	}
	states := map[place]squeeze{}
	natural := naturalSpaces(rows)
	left, right, known := textWidth(rows)
	for _, row := range rows {
		switch {
		case row.words() >= lineSpaces:
			if row.near(natural) {
				states[place{row.page, row.line}] = nearWords
			}
		case known && (max(0, row.left-left)+max(0, right-row.right) <= lineLeft*row.size || row.left < right && row.right-right >= stickingOut*row.size):
			states[place{row.page, row.line}] = wholeWidth
		}
	}
	for _, own := range found {
		for index := range own.Glyphs {
			glyph := &own.Glyphs[index]
			glyph.Squeezed = states[place{glyph.Page, rowPlace(glyph.Line)}]
		}
	}
}

func (r printedRow) words() int {
	count := 0
	for _, spaces := range r.spaces {
		count += len(spaces)
	}
	return count
}

// near is whether all words of the line stand nearer than their fonts have them.
func (r printedRow) near(natural map[fontOf]float64) bool {
	for font, spaces := range r.spaces {
		own, ok := natural[font]
		if !ok || slices.Max(spaces) > squeezedWords*own {
			return false
		}
	}
	return true
}

// naturalSpaces are the word spaces the fonts have: TeX stretches as many lines as it shrinks, and leaves the last one of a paragraph as it is.
func naturalSpaces(rows []printedRow) map[fontOf]float64 {
	all := map[fontOf][]float64{}
	for _, row := range rows {
		for font, spaces := range row.spaces {
			all[font] = append(all[font], spaces...)
		}
	}
	found := map[fontOf]float64{}
	for font, spaces := range all {
		if len(spaces) >= fewSpaces {
			slices.Sort(spaces)
			found[font] = spaces[len(spaces)/2]
		}
	}
	return found
}

// textWidth is where most lines with words begin and end; false when there are few.
func textWidth(rows []printedRow) (left, right float64, known bool) {
	counts := map[[2]float64]int{}
	var best [2]float64
	for _, row := range rows {
		if row.words() < lineSpaces {
			continue
		}
		sides := [2]float64{round(row.left, 0), round(row.right, 0)}
		counts[sides]++
		if counts[sides] > counts[best] || counts[sides] == counts[best] && sides[0] < best[0] {
			best = sides
		}
	}
	return best[0], best[1], counts[best] >= fewLines
}

// squeezed is whether the printed line of a binary sign shows that TeX squeezed it, and the room beside the sign on the page is no more than a binary
// sign has. The strokes of \setminus and \backslash are one glyph, and only the first is a binary sign: what is left of its room tells it.
func squeezed(line []pair, at int, gap gapOf, display bool) bool {
	const left, most = 0.005, 0.3
	sign := line[at][0]
	if sign.Squeezed&nearWords == 0 && (!display || sign.Squeezed&wholeWidth == 0) || gap.printed+gap.wider > most {
		return false
	}
	return !strings.Contains(strokes, sign.Char) || at+1 < len(line) && line[at+1][0].Left-sign.Right > left
}

// strokes are the binary signs that are printed as one with an ordinary one.
const strokes = `\`

// binarySigns are all signs that may have lost their space.
const binarySigns = shrinking + strokes
