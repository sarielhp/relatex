package pageverify

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The room between two signs next to each other on a line of a formula: as wide on the page as printed. A browser that leaves no
// space around a sign, or one where none is printed, changes what a reader takes for one term.

const (
	// gapSigns is how far the room of two neighbours may differ, in em; gapLoaded that of two with scripts or limits between them,
	// whose letters are as wide as the page's font has them; gapWide the part of a wide room, between two columns or beside a \quad.
	gapSigns  = 0.2
	gapLoaded = 0.4
	gapWide   = 0.3
	// Print stretches and shrinks the space of a formula in a line of text; only signs that touch, nearer than this, are compared there.
	gapTouching = 0.08
)

// gapOf is a pair of neighbours, by how much their room on the page is wider than printed.
type gapOf struct {
	one, other pair
	printed    float64
	wider      float64
}

// setting is how a formula stands: as a display, as one whose columns share what the line leaves (align), wider on the page, and with which
// lines in print.
type setting struct {
	display, aligned bool
	lines            []Line
}

func gapFindings(pairs []pair, set setting) []fault {
	var worst gapOf
	count := 0
	lines := signLines(pairs)
	for _, line := range lines {
		for index := 1; index < len(line); index++ {
			gap, differs := gapBetween(line[index-1], line[index], pairs, set.display)
			if !differs || shrunk(line, index, gap, pairs, set.display) || set.aligned && gap.stretched() || underLabel(gap, pairs) || inColumn(gap, lines, pairs) ||
				startsInPlace(gap, pairs, set.lines) || squeezedBetween(gap, pairs, set.display) {
				continue
			}
			count++
			if math.Abs(gap.wider) > math.Abs(worst.wider) {
				worst = gap
			}
		}
	}
	if count == 0 {
		return nil
	}
	return []fault{{kind: "gap", text: "between «" + worst.one[0].Char + "» and «" + worst.other[0].Char + "» " + number(round(worst.printed, 2)) +
		" em are printed, on the page " + number(round(worst.printed+worst.wider, 2)) + " em"}}
}

// signLines are the signs of full size that stand on one line in print and on the page, from left to right. Roots, braces over a part
// and accents reach over other signs.
func signLines(pairs []pair) [][]pair {
	var full []pair
	for _, own := range pairs {
		if own[0].Size > 0.9 && own[1].Size > 0.9 && !checkedApart[own[0].Char] && !own[0].arrow() && !own[0].Label {
			full = append(full, own)
		}
	}
	slices.SortStableFunc(full, func(one, other pair) int {
		return cmp.Or(cmp.Compare(one[0].Row, other[0].Row), cmp.Compare(round(one[0].stand(), 0), round(other[0].stand(), 0)), cmp.Compare(one[0].Left, other[0].Left))
	})
	var lines [][]pair
	for index, own := range full {
		if index == 0 || !besideEachOther(full[index-1], own) {
			lines = append(lines, nil)
		}
		lines[len(lines)-1] = append(lines[len(lines)-1], own)
	}
	return lines
}

func besideEachOther(one, other pair) bool {
	for side := range one {
		if one[side].Row != other[side].Row || math.Abs(one[side].stand()-other[side].stand()) > apartSigns || other[side].Left < one[side].Left {
			return false
		}
	}
	return true
}

// printedReach is where a sign begins and ends in print; the dots of ⋱ are one sign on the page, which ends with the last of them.
func printedReach(sign pair, pairs []pair) [2]float64 {
	reach := [2]float64{sign[0].Left, sign[0].Right}
	if sign[0].Char != "." {
		return reach
	}
	for _, own := range pairs {
		if own[0].Char == "." && own[0].Row == sign[0].Row && own[1].Start == sign[1].Start && own[1].End == sign[1].End && math.Abs(own[0].middle()-sign[0].middle()) < 1 {
			reach = [2]float64{min(reach[0], own[0].Left), max(reach[1], own[0].Right)}
		}
	}
	return reach
}

// narrowDots is the half of what the sign ⋱ of the page is narrower than the three dots of print: it stands in the middle of their room.
func narrowDots(sign pair, pairs []pair) float64 {
	reach := printedReach(sign, pairs)
	if reach == [2]float64{sign[0].Left, sign[0].Right} {
		return 0
	}
	return max(0, reach[1]-reach[0]-(sign[1].End-sign[1].Start)) / 2
}

func gapBetween(one, other pair, pairs []pair, display bool) (gapOf, bool) {
	gap := gapOf{one: one, other: other, printed: printedReach(other, pairs)[0] - printedReach(one, pairs)[1]}
	if one[0].Set == other[0].Set && one[0].Left == other[0].Left {
		// The two letters of a ligature are one glyph, and touch.
		gap.printed = 0
	}
	gap.wider = other[1].Start - one[1].End - gap.printed
	if fromStart := gap.wider + leans(one); strings.Contains(armed, one[0].Char) || capital(one[0].Char) && math.Abs(fromStart) < math.Abs(gap.wider) {
		gap.wider = fromStart
	}
	gap.wider -= smallLetters(one, other, pairs) + narrowDots(one, pairs) + narrowDots(other, pairs)
	if gap.wider < 0 && scriptFont.MatchString(one[0].Font) {
		gap.wider = min(0, gap.wider+scriptRoom)
	}
	if closedWord(one, other) && gap.wider < 0 && gap.printed < italicRoom || kernedPoint(one, other, gap) {
		return gap, false
	}
	if !display && gap.printed > gapTouching || one[1].Set == other[1].Set || one[1].End <= one[1].Start || other[1].End <= other[1].Start {
		return gap, false
	}
	allowed := gapSigns
	if slices.ContainsFunc(pairs, func(own pair) bool {
		return own != one && own != other && own[0].Row == one[0].Row && own[0].centre() > one[0].Left && own[0].centre() < other[0].Right
	}) {
		allowed = gapLoaded
	}
	return gap, math.Abs(gap.wider) > max(allowed, gapWide*gap.printed)
}

// smallLetters is how much wider the scripts between two signs are on the page than in print, where that is a matter of their letters: the small sizes
// of a paper's font are drawn wider than those of the page's one (papers6/0836, Computer Modern at 5 pt), and seldom narrower.
func smallLetters(one, other pair, pairs []pair) float64 {
	const (
		script, tiny                     = 0.9, 0.6
		leastScript, leastTiny, atWidest = 0.8, 0.62, 1.1
	)
	least, sides := leastScript, [2][2]float64{{math.Inf(1), math.Inf(-1)}, {math.Inf(1), math.Inf(-1)}}
	for _, own := range pairs {
		if own[0].Size > script || own[0].Row != one[0].Row || own[0].Left < one[0].centre() || own[0].Right > other[0].centre() || math.Abs(own[0].middle()-one[0].middle()) > 2 {
			continue
		}
		if own[0].Size < tiny {
			least = leastTiny
		}
		for side, sign := range own {
			sides[side] = [2]float64{min(sides[side][0], sign.Left), max(sides[side][1], sign.Right)}
		}
	}
	printed, shown := sides[0][1]-sides[0][0], sides[1][1]-sides[1][0]
	if math.IsInf(printed, 0) || shown < least*printed || shown > atWidest*printed {
		return 0
	}
	return shown - printed
}

// italicRoom is more than the most that LuaTeX leaves after a letter for its leaning, as text italic letters have it.
const italicRoom = 0.26

// scriptFont is the font of \mathscr, whose capitals lean far over the next sign: TeX leaves up to scriptRoom behind them. The page shows the
// upright script letters of its own font (papers3/0853).
var scriptFont = regexp.MustCompile(`(?i)^rsfs`)

const scriptRoom = 0.32

// textItalic are the fonts of slanted text.
var textItalic = regexp.MustCompile(`(?i)^(cm(bx)?(ti|sl)\d|lmroman\w*-(bold)?(italic|oblique))|-(bold|semibold|medium)?-?ital`)

// closedWord is whether two letters are of a word set with \mathit: LuaTeX leaves room after each letter that leans (0.21 em after an f), pdfTeX and
// the page do not (papers2/0469, "breakfast").
func closedWord(one, other pair) bool {
	return one[0].Font == other[0].Font && textItalic.MatchString(one[0].Font) && letter(one[0].Char) && letter(other[0].Char)
}

// kernedPoint is whether a comma or a full stop is printed under the arm of the letter before it ("P," of txfonts, papers4/1063): only a kern of the
// printed font sets it there, which the page's font has not. On the page it stands right behind the letter, no further than the letter leans.
func kernedPoint(one, other pair, gap gapOf) bool {
	return points[other[0].Char] && letter(one[0].Char) && one[0].Font == other[0].Font && gap.printed < 0 && gap.wider > 0 && gap.printed+gap.wider <= leaningRoom
}

func letter(char string) bool {
	first, size := utf8.DecodeRuneInString(char)
	return size == len(char) && unicode.IsLetter(first)
}

// armed signs lean over the next one: TeX's box of an integral ends before its arm, and the room for the arm follows; the box of a browser's
// font has the arm in it. The next sign starts at the same place in both. So it is with a calligraphic capital, which is read as a plain one.
const armed = "∫∬∭∮∯∰"

func capital(char string) bool { return len(char) == 1 && char >= "A" && char <= "Z" }

// leans is how much wider a sign's box is on the page than in print.
func leans(sign pair) float64 {
	return sign[1].End - sign[1].Start - (sign[0].Right - sign[0].Left)
}

// shrinking are signs whose space TeX gives up, all of it, to fit a line of text: 4mu plus 2mu minus 4mu.
const shrinking = "+−-±∓×⋅·∗∘∧∨∩∪⊕⊖⊗⊘⊙⊎⊓⊔∖÷"

// leaningRoom is the most that TeX leaves after a letter of a formula for its leaning and that is no space (T, 0.139 em).
const leaningRoom = 0.16

// dotsBefore is whether two dots or more stand before a sign (⋯ ⊕).
func dotsBefore(line []pair, at int) bool {
	return at > 1 && line[at-1][0].Char == "⋅" && line[at-2][0].Char == "⋅"
}

// dotsAfter is whether the two signs are a binary one and the first dot of a group (⊕ ⋯), which is none itself.
func dotsAfter(line []pair, index int) bool {
	const dot = "⋅"
	return line[index][0].Char == dot && index+1 < len(line) && line[index+1][0].Char == dot &&
		line[index-1][0].Char != dot && strings.Contains(binarySigns, line[index-1][0].Char)
}

// shrunk is whether the two signs touch because TeX shrank the line: a binary sign has no room on its other side either, or ends the line
// there, and the page has room on both sides. A sign of a number, which has none after it, has nothing before it that it joins. Where the line
// itself shows that TeX squeezed it (squeezed.go), a fraction or a bracket may stand beside the sign, and signs in boxes of their own keep their room.
func shrunk(line []pair, index int, gap gapOf, pairs []pair, display bool) bool {
	touching := gapTouching
	if letter(gap.one[0].Char) {
		touching = leaningRoom
	}
	at := index
	if !strings.Contains(binarySigns, gap.other[0].Char) || dotsAfter(line, index) {
		at--
	}
	if gap.printed > touching || gap.wider < 0 || joinsNothing(line, at, pairs) {
		return false
	}
	if strings.Contains(binarySigns, line[at][0].Char) && squeezed(line, at, gap, display) {
		return true
	}
	if keepsRoom(line, at) {
		return false
	}
	switch {
	case strings.Contains(shrinking, gap.other[0].Char):
		return index+1 == len(line) || roomLost(line[index], line[index+1])
	case strings.Contains(shrinking, gap.one[0].Char):
		return index > 1 && roomLost(line[index-2], line[index-1]) || joinsScript(gap.one, pairs)
	}
	return false
}

// scriptSpaces is the most that TeX leaves of itself between a small sign and the one after it: after a script that ends with another one twice
// its \scriptspace, after a fraction \nulldelimiterspace (0.12 em), with what the letters' boxes differ. A binary sign has 0.22 em more.
const scriptSpaces = 0.22

// joinsScript is whether a script or a fraction stands right before a sign in print and with room on the page: the sign joins it.
func joinsScript(sign pair, pairs []pair) bool {
	const small = 0.9
	return slices.ContainsFunc(pairs, func(own pair) bool {
		return own[0].Size <= small*sign[0].Size && own[0].Row == sign[0].Row && own[0].Left < sign[0].Left && math.Abs(own[0].middle()-sign[0].middle()) < 1 &&
			sign[0].Left-own[0].Right < scriptSpaces*sign[0].Size && roomLost(own, sign)
	})
}

// stretched is whether a room is that between two columns of an align, a share of what is left of the line: a cell begins after it.
func (g gapOf) stretched() bool {
	const least = 3.0
	return g.printed > least && g.wider > 0 && g.other[1].Drawn != nil && g.other[1].Drawn.Cell
}

// underLabel is whether the first sign ends a part with a label under or over it that reaches as far as the next sign (\underbrace): its
// letters say how far, in print and on the page.
func underLabel(gap gapOf, pairs []pair) bool {
	left, right := labelReach(gap, pairs)
	return labelInPlace(gap, left, right) && right[0] > gap.one[0].Right && right[1] > gap.one[1].Right &&
		math.Abs(gap.other[1].Start-right[1]-(gap.other[0].Left-right[0])) <= gapSigns
}

// inColumn is whether the second sign begins a column, in print and on the page, that stands right in another line: the entry before it
// is as wide as its letters are (the cases of papers3/0789).
func inColumn(gap gapOf, lines [][]pair, pairs []pair) bool {
	const same = 0.1
	for _, line := range lines {
		for index := 1; index < len(line); index++ {
			own := line[index]
			if own == gap.other || own[0].Row != gap.other[0].Row || math.Abs(own[0].Left-gap.other[0].Left) > same || math.Abs(own[1].Start-gap.other[1].Start) > same {
				continue
			}
			if another, differs := gapBetween(line[index-1], own, nil, true); !differs && another.printed > gapSigns && entriesAgree(gap, lines, line[:index], pairs) {
				return true
			}
		}
	}
	return false
}

// roomLost is whether the page has more room between two signs than print, by half of what stands beside a binary sign.
func roomLost(one, other pair) bool {
	const half = 0.11
	return other[1].Start-one[1].End-(other[0].Left-one[0].Right) > half
}
