package pageverify

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// The lines of a formula, each by the signs next to it on both sides (lines.rb): the line of a fraction, a
// root or an overline, a frame, the lines of an array. A line of print is found on the page by the signs it
// stands beside there, wherever that is.

// Line is a drawn or printed line; Row is the printed page, or 0.
type Line struct {
	Left, Top, Right, Bottom float64
	Row                      int
}

func (l Line) across() bool    { return l.Right-l.Left > l.Bottom-l.Top }
func (l Line) x() float64      { return float64((l.Left + l.Right) / 2) }
func (l Line) y() float64      { return float64((l.Top + l.Bottom) / 2) }
func (l Line) length() float64 { return math.Max(l.Right-l.Left, l.Bottom-l.Top) }

const (
	// A line belongs to the signs at most lineReach from it, in em, and to those at most lineNext further
	// than the nearest.
	lineReach = 2.2
	lineNext  = 0.45
	// The signs over a line and those under it are both its own unless one side is lineFar further away, as
	// the numerator over a root.
	lineFar = 0.35
	// lineJoin is how far apart two pieces of one printed line are at most, in em; the browser draws a line
	// in one piece.
	lineJoin  = 0.12
	lineTouch = 0.02
	// lineRow is how far apart, in em, the page draws two lines that touch in print at most.
	lineRow   = 0.3
	lineLevel = 0.03
	// sameLine is the part of the signs beside the shorter one that a line shares with its counterpart.
	sameLine = 0.5
	// shortLine: a shorter line, in em, is a sign's own.
	shortLine = 0.15
	// The letters of a script are smaller than this part of those they belong to.
	scriptSize = 0.85
	mergedLine = "is a line of its own in print, on the page one with the next"
)

// besides are the places of the signs next to a line: twice the place of a sign in the pairs, and one more
// for those on its far side.
type besides []int

// lineSide is the lines of one side with the signs next to each.
type lineSide struct {
	lines  []Line
	beside []besides
}

type ownLine struct {
	line   Line
	beside besides
}

func (s lineSide) at(index int) ownLine { return ownLine{s.lines[index], s.beside[index]} }

// lineFindings: printed and drawn are the lines of both sides in ems; bars the printed lines that are a sign
// of a font, the macrons of \bar; glyphs those of the page.
func lineFindings(printed, drawn []Line, pairs []pair, bars, glyphs []*Sign) []fault {
	inPrint := sideLines(printed, pairs, 0, lineJoin, bars)
	page := sideLines(drawn, pairs, 1, lineTouch, glyphs)
	rooms := roomFindings(inPrint.lines[:len(inPrint.lines)-len(bars)], page.lines[:len(page.lines)-len(glyphs)], pairs)
	inked := len(page.lines) - len(glyphs)
	onPrint, onPage := slices.Concat(printed, inPrint.lines[len(inPrint.lines)-len(bars):]), page.lines
	page, inked = inARow(inPrint, page, inked)
	kept := match(inPrint.beside, page.beside, inPrint.lines, page.lines)
	matched, used := map[int]bool{}, map[int]bool{}
	var shown []besides
	for _, own := range kept {
		matched[own[0]], used[own[1]] = true, true
		shown = append(shown, page.beside[own[1]])
	}
	printBare, pageBare := inPrint.bare(pairs, 0), page.bare(pairs, 1)
	var found []fault
	for index, line := range inPrint.lines {
		if !matched[index] && len(inPrint.beside[index]) > 0 && !pageBare[placeOf(line, pairs, 0)] && !standsThere(line, inPrint.beside[index], 0, onPrint, onPage, pairs) {
			// A bar over a sign of a frame without room lies on the frame, which has been told.
			if wrong := lostLine(line, inPrint.beside[index], shown, pairs); len(rooms) == 0 || !strings.HasSuffix(wrong.text, mergedLine) {
				found = append(found, wrong)
			}
		}
	}
	for index, line := range page.lines {
		if !used[index] && len(page.beside[index]) > 0 && !printBare[placeOf(line, pairs, 1)] && !standsThere(line, page.beside[index], 1, onPage, onPrint, pairs) {
			found = append(found, lineFault("on the page", "not printed", line, page.beside[index], pairs))
		}
	}
	for _, own := range kept {
		if wrong, ok := alongOthers(inPrint.at(own[0]), page.at(own[1]), pairs, own[1] < inked); ok {
			found = append(found, wrong)
		}
	}
	return append(rooms, found...)
}

// inARow makes the lines of the page one where print has one line over the signs of them all: overlines in a row touch in print.
// The first inked lines of the page are drawn ones.
func inARow(inPrint, page lineSide, inked int) (joined lineSide, left int) {
	for _, own := range inPrint.beside {
		row := page.rowOver(own, inked)
		if len(row) < 2 {
			continue
		}
		joined = lineSide{slices.Clone(page.lines), slices.Clone(page.beside)}
		first := row[0]
		joined.lines[first].Right, joined.beside[first] = page.lines[row[len(row)-1]].Right, own
		slices.Sort(row)
		for _, index := range slices.Backward(row) {
			if index != first {
				joined.lines, joined.beside = slices.Delete(joined.lines, index, index+1), slices.Delete(joined.beside, index, index+1)
			}
		}
		return inARow(inPrint, joined, inked-len(row)+1)
	}
	return page, inked
}

// rowOver are the lines, from left to right, that stand beside these signs only and beside all of them, each next to the one before
// it; nil where they are no such row.
func (s lineSide) rowOver(signs besides, inked int) []int {
	var row []int
	covered := 0
	for index, own := range s.beside[:inked] {
		if len(own) > 0 && s.lines[index].across() && shared(signs, own) == len(own) {
			row = append(row, index)
			covered += len(own)
		}
	}
	slices.SortFunc(row, func(a, b int) int { return cmp.Compare(s.lines[a].Left, s.lines[b].Left) })
	for at := 1; at < len(row); at++ {
		one, other := s.lines[row[at-1]], s.lines[row[at]]
		if one.Row != other.Row || math.Abs(one.Top-other.Top) > 2*lineLevel || other.Left < one.Right-lineTouch || other.Left > one.Right+lineRow {
			return nil
		}
	}
	if covered != len(signs) {
		return nil
	}
	return row
}

// bare are the places of the lines beside no sign, as the \bar over nothing that names the operator.
func (s lineSide) bare(pairs []pair, side int) map[int]bool {
	found := map[int]bool{}
	for index, line := range s.lines {
		if len(s.beside[index]) == 0 && line.across() {
			found[placeOf(line, pairs, side)] = true
		}
	}
	return found
}

// placeOf is how many signs stand before a line on its row.
func placeOf(line Line, pairs []pair, side int) int {
	before := 0
	for _, own := range pairs {
		if own[side].Row == line.Row && own[side].centre() < line.x() {
			before++
		}
	}
	return before
}

// alongOthers: inked is whether where the page has the line is known from its ink; of the sign of a font only
// the box is known.
func alongOthers(inPrint, page ownLine, pairs []pair, inked bool) (fault, bool) {
	if inPrint.line.across() && inPrint.beside.throughSigns() != page.beside.throughSigns() {
		where, other := "through", "not through them"
		if page.beside.throughSigns() {
			where, other = "beside", "through them"
		}
		return fault{kind: "line", text: "a line is printed " + where + " «" + lineText(onSide(inPrint.beside, inPrint.beside[0]%2), pairs) + "», on the page " + other}, true
	}
	if wrong, ok := otherLength(inPrint, page, pairs); ok || !inked {
		return wrong, ok
	}
	return overlineFinding(inPrint, page, pairs)
}

// sideLines reads the lines of one side: as they are seen, then those that are signs of a font.
func sideLines(lines []Line, pairs []pair, side int, join float64, bars []*Sign) lineSide {
	signs := sideOf(pairs, side)
	seen := whole(lines, signs, join)
	found := lineSide{seen, beside(seen, signs)}
	for _, bar := range bars {
		found.beside = append(found.beside, under(bar, signs))
		found.lines = append(found.lines, Line{bar.Left, bar.Top, bar.Right, bar.Top + 0.04, bar.Row})
	}
	return found
}

// under is the signs a printed macron belongs to: the one set after it, and those it reaches over.
func under(bar *Sign, signs []*Sign) besides {
	first := -1
	for index, sign := range signs {
		if sign.Set > bar.Set && (first < 0 || sign.Set < signs[first].Set) {
			first = index
		}
	}
	if first < 0 {
		return nil
	}
	// Over a letter with scripts it is centred over them all, and may stand over a script alone.
	if own := scriptUnder(bar, signs[first:]); own > 0 && bar.centre() > signs[first].Right {
		return besides{(first+own)*2 + 1}
	}
	place := 1
	if bar.Top > signs[first].Line {
		place = 0
	}
	// The scripts of a slanted letter may stand under the end of its bar.
	count := 0
	for first+count < len(signs) && signs[first+count].Size > scriptSize*signs[first].Size &&
		signs[first+count].centre() >= bar.Left && signs[first+count].centre() <= bar.Right {
		count++
	}
	var found besides
	for index := first; index < first+max(count, 1); index++ {
		found = append(found, index*2+place)
	}
	return found
}

// scriptUnder is the place of the highest script of the first sign that a third of the bar is over, 0 for none.
func scriptUnder(bar *Sign, signs []*Sign) int {
	found := 0
	for index := 1; index < len(signs) && signs[index].Size <= scriptSize*signs[0].Size; index++ {
		own := signs[index]
		over := math.Min(own.Right, bar.Right) - math.Max(own.Left, bar.Left)
		if own.Top > bar.Top && 3*over >= bar.width() && (found == 0 || own.Top < signs[found].Top) {
			found = index
		}
	}
	return found
}

// lostLine: two lines of print may be one on the page, as those of two fractions side by side.
func lostLine(line Line, signs besides, others []besides, pairs []pair) fault {
	for _, own := range others {
		if shared(own, signs)*2 >= len(signs) {
			return fault{kind: "line", text: "the line beside «" + lineText(signs, pairs) + "» " + mergedLine}
		}
	}
	return lineFault("printed", "not on the page", line, signs, pairs)
}

func shared(one, other besides) int {
	count := 0
	for _, sign := range other {
		if slices.Contains(one, sign) {
			count++
		}
	}
	return count
}

// otherLength finds a line along other signs than in print: neither those over it nor those under it are, by
// half, along both.
func otherLength(inPrint, page ownLine, pairs []pair) (fault, bool) {
	if !inPrint.line.across() || max(len(inPrint.beside), len(page.beside)) <= 2 {
		return fault{}, false
	}
	if alike(inPrint, page, 0, pairs) || alike(inPrint, page, 1, pairs) {
		return fault{}, false
	}
	return fault{kind: "line", text: "a line is printed beside «" + lineText(inPrint.beside, pairs) + "», on the page beside «" + lineText(page.beside, pairs) + "»"}, true
}

func alike(inPrint, page ownLine, side int, pairs []pair) bool {
	own, shown := onSide(inPrint.beside, side), onSide(page.beside, side)
	return len(own) > 0 && len(shown) > 0 && along(own, page.line, pairs, 1) && along(shown, inPrint.line, pairs, 0)
}

func onSide(signs besides, side int) besides {
	var found besides
	for _, sign := range signs {
		if sign%2 == side {
			found = append(found, sign)
		}
	}
	return found
}

func along(signs besides, line Line, pairs []pair, side int) bool {
	count := 0
	for _, sign := range signs {
		if centre := pairs[sign/2][side].centre(); centre >= line.Left-lineJoin && centre <= line.Right+lineJoin {
			count++
		}
	}
	return count*2 >= len(signs)
}

func lineFault(where, other string, line Line, signs besides, pairs []pair) fault {
	over, below := lineText(onSide(signs, 0), pairs), lineText(onSide(signs, 1), pairs)
	first, second := "after", "before"
	if line.across() {
		first, second = "under", "over"
	}
	var place []string
	if over != "" {
		place = append(place, first+" «"+over+"»")
	}
	if below != "" {
		place = append(place, second+" «"+below+"»")
	}
	return fault{kind: "line", text: "a line " + strings.Join(place, " and ") + " is " + where + " and " + other}
}

func lineText(signs besides, pairs []pair) string {
	sorted := slices.Clone(signs)
	slices.Sort(sorted)
	var found []string
	for _, sign := range sorted {
		found = append(found, pairs[sign/2][0].Char)
	}
	if len(found) > 12 {
		return strings.Join(found[:12], "") + "…"
	}
	return strings.Join(found, "")
}

type likeness struct {
	like       float64
	one, other int
}

// match pairs the printed lines with their counterparts, the best counterparts first.
func match(inPrint, page []besides, printed, drawn []Line) [][2]int {
	owners := map[int][]int{}
	for index, signs := range page {
		for _, sign := range signs {
			owners[sign] = append(owners[sign], index)
		}
	}
	var closest []likeness
	for index, signs := range inPrint {
		for other, count := range sharing(signs, owners) {
			if float64(count) < sameLine*float64(min(len(signs), len(page[other]))) {
				continue
			}
			closest = append(closest, likeness{likenessOf(len(signs), len(page[other]), count, printed[index].length(), drawn[other].length()), index, other})
		}
	}
	slices.SortFunc(closest, func(a, b likeness) int {
		return cmp.Or(-cmp.Compare(a.like, b.like), cmp.Compare(a.one, b.one), cmp.Compare(a.other, b.other))
	})
	one, other := map[int]bool{}, map[int]bool{}
	var found [][2]int
	for _, own := range closest {
		if one[own.one] || other[own.other] {
			continue
		}
		one[own.one], other[own.other] = true, true
		found = append(found, [2]int{own.one, own.other})
	}
	return found
}

// sharing counts for each line of the page the signs it shares with these.
func sharing(signs besides, owners map[int][]int) map[int]int {
	found := map[int]int{}
	for _, sign := range signs {
		for _, other := range owners[sign] {
			found[other]++
		}
	}
	return found
}

// likenessOf is how like two lines are, by the signs beside them and their lengths.
func likenessOf(own, shown, common int, lengths ...float64) float64 {
	return float64(common)/float64(min(own, shown)) + float64(common)/float64(own+shown-common) -
		math.Abs(lengths[0]-lengths[1])/math.Max(lengths[0], lengths[1])
}
