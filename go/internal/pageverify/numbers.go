package pageverify

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// The number of a display: on the page it stands on the line it is printed on (numbers.rb).

const (
	// How far from the line of a sign, in em, a number still stands on it, and how far it does not.
	numberOn  = 0.15
	numberOff = 0.5
	// The same for the middle of a formula of several rows, whose distance is the page's own.
	numberMiddle = 0.6
	numberAway   = 1.1
	// numberRoom is the room between a formula and its number, in em.
	numberRoom = 1.0
)

// numberApart separates the printed signs that are the display's number from the others: TeX sets it first or
// last, as the page writes it.
func numberApart(printed []*Sign, labels []DrawnSign) (numbered, others []*Sign) {
	var text []string
	for _, label := range labels {
		text = append(text, spell(label.Text)...)
	}
	count := len(text)
	if count == 0 || len(printed) < count {
		return nil, printed
	}
	if last := len(printed) - count; slices.Equal(chars(printed[last:]), text) {
		return printed[last:], printed[:last]
	}
	if slices.Equal(chars(printed[:count]), text) {
		return printed[:count], printed[count:]
	}
	return nil, printed
}

// withoutNumber is the added signs, none when they are those of the number printed beside the formula, which
// the page has in it.
func withoutNumber(added []*Sign, own *PrintedFormula) []*Sign {
	text := chars(added)
	for _, beside := range own.Numbers {
		var spelled []string
		for _, char := range beside.Text {
			spelled = append(spelled, spell(string(char))...)
		}
		if slices.Equal(spelled, text) {
			return nil
		}
	}
	return added
}

// noRoomBeside is whether the number stands below a formula that leaves it no room at the right edge of the text, column: TeX, too, sets the
// number of such a formula on a line of its own.
func noRoomBeside(column *float64, signs, labels []DrawnSign) bool {
	if column == nil || len(signs) == 0 || len(labels) == 0 {
		return false
	}
	right, bottom := math.Inf(-1), math.Inf(-1)
	for _, sign := range signs {
		right, bottom = max(right, sign.Right), max(bottom, sign.Bottom)
	}
	left, end, top := math.Inf(1), math.Inf(-1), math.Inf(1)
	for _, label := range labels {
		left, end, top = min(left, label.Left), max(end, label.Right), min(top, label.Top)
	}
	return top >= bottom && *column-right < end-left+numberRoom*drawnUnit(signs)
}

// numberFindings: printed is the number's printed signs; where they are the text's, their line is the one
// print has beside the formula. em is the page's.
func numberFindings(own *PrintedFormula, printed []*Sign, labels []DrawnSign, pairs []pair, em float64) []fault {
	if len(labels) == 0 || len(pairs) == 0 {
		return nil
	}
	var text strings.Builder
	for _, label := range labels {
		text.WriteString(label.Text)
	}
	var line float64
	if len(printed) > 0 {
		line = printed[0].Line
	} else {
		found, ok := besideLine(own, text.String())
		if !ok {
			return nil
		}
		line = found
	}
	page := labels[0].Line / em
	if found, ok := onSignLine(pairs, text.String(), line, page); ok {
		return found
	}
	return besideMiddle(pairs, text.String(), line, page)
}

// onSignLine is the faults of a number printed on the line of a sign; false when it is on the line of none. An accent tells no line: the font
// that draws it on the page may hold it at another height.
func onSignLine(pairs []pair, text string, line, page float64) ([]fault, bool) {
	best := -1
	var away, left float64
	for index, own := range pairs {
		if own[0].Size <= 0.9 || own[0].tall() || own[0].accent() {
			continue
		}
		distance := round(math.Abs(own[0].stand()-line), 2)
		if best < 0 || distance < away || (distance == away && own[0].Left < left) {
			best, away, left = index, distance, own[0].Left
		}
	}
	if best < 0 || math.Abs(pairs[best][0].stand()-line) > numberOn {
		return nil, false
	}
	moved := page - pairs[best][1].stand()
	if math.Abs(moved) < numberOff {
		return nil, true
	}
	return []fault{numberFault(text, "on the line of «"+pairs[best][0].Char+"»", moved)}, true
}

func besideMiddle(pairs []pair, text string, line, page float64) []fault {
	inPrint, shown := middleOf(sideOf(pairs, 0)), middleOf(sideOf(pairs, 1))
	away := page - 0.25 - shown
	if math.Abs(line-0.25-inPrint) >= numberMiddle || math.Abs(away) <= numberAway {
		return nil
	}
	return []fault{numberFault(text, "beside the middle of its formula", away)}
}

func middleOf(signs []*Sign) float64 {
	top, bottom := signs[0].Top, signs[0].Bottom
	for _, sign := range signs {
		top, bottom = math.Min(top, sign.Top), math.Max(bottom, sign.Bottom)
	}
	return (top + bottom) / 2
}

func numberFault(text, place string, away float64) fault {
	direction := "above"
	if away > 0 {
		direction = "below"
	}
	return fault{kind: "number", text: fmt.Sprintf("the number %s is printed %s, on the page %s em %s it", text, place, number(round(math.Abs(away), 2)), direction)}
}

// besideLine is the line, in ems, of the one number printed beside the formula with this text.
func besideLine(own *PrintedFormula, text string) (float64, bool) {
	var found []float64
	for _, beside := range own.Numbers {
		if beside.Text == text {
			found = append(found, beside.Line)
		}
	}
	if len(found) != 1 {
		return 0, false
	}
	return found[0] / printedUnit(own.Glyphs), true
}

// withoutMarks is the lost signs without the marks of notes beside the formula, each taken once.
func withoutMarks(lost []*Sign, marks []string) []*Sign {
	for _, mark := range marks {
		text := spell(mark)
		for start := len(lost) - len(text); start >= 0 && len(text) > 0; start-- {
			run := lost[start : start+len(text)]
			if slices.Equal(chars(run), text) && !slices.ContainsFunc(run, func(sign *Sign) bool { return sign.Size > smallerSize }) {
				lost = slices.Delete(slices.Clone(lost), start, start+len(text))
				break
			}
		}
	}
	return lost
}

// wordsBeside is how many signs in a row make words of the page beside the formula.
const wordsBeside = 4

// spokenBeside is the lost signs without the words that the page has beside the formula: a run of at least
// wordsBeside signs that stands there in full.
func spokenBeside(lost []*Sign, labels []DrawnSign) []*Sign {
	var beside strings.Builder
	for _, label := range labels {
		beside.WriteString(strings.Join(spell(label.Text), ""))
	}
	var found []*Sign
	start := 0
	for index := 1; index <= len(lost); index++ {
		if index < len(lost) && lost[index].Set <= lost[index-1].Set+1 {
			continue
		}
		if run := lost[start:index]; len(run) < wordsBeside || !strings.Contains(beside.String(), strings.Join(chars(run), "")) {
			found = append(found, run...)
		}
		start = index
	}
	return found
}
