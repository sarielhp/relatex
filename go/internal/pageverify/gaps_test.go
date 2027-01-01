package pageverify

import (
	"slices"
	"testing"
)

// boxAt is a sign of the line whose box begins at left and is half an em wide.
func boxAt(char string, set int, left float64) *Sign {
	own := signAt(char, set, left, 0)
	own.Start, own.End = left, left+0.5
	return own
}

// Three signs in a row, printed next to each other and with a space, and on the page with these distances.
func rowOfSigns(first, second float64) []pair {
	return []pair{{boxAt("−", 0, 0), boxAt("−", 0, 0)}, {boxAt("t", 1, 0.5), boxAt("t", 1, 0.5+first)},
		{boxAt("s", 2, 1.3), boxAt("s", 2, 1+first+second)}}
}

func TestRoomBetweenSigns(t *testing.T) {
	for _, one := range []struct {
		first, second   float64
		display, differ bool
	}{
		{0, 0.3, true, false},
		{0.22, 0.3, true, true},
		{0.22, 0.3, false, true},
		// Print stretches the spaces of a line of text.
		{0, 0.6, false, false},
		{0, 0.6, true, true},
		{0, 0, true, true},
	} {
		got := faultKinds(gapFindings(rowOfSigns(one.first, one.second), setting{display: one.display}))
		if want := []string{"gap"}; one.differ != slices.Equal(got, want) {
			t.Errorf("%+v: %v", one, got)
		}
	}
}

// A script between two signs has the page's own letters, and the room may differ more.
func TestRoomAcrossAScript(t *testing.T) {
	script := func(left float64) *Sign {
		own := signAt("i", 3, left, 0.2)
		own.Size, own.Right = 0.7, left+0.2
		return own
	}
	pairs := []pair{{boxAt("a", 0, 0), boxAt("a", 0, 0)}, {script(0.5), script(0.5)}, {boxAt("b", 1, 0.8), boxAt("b", 1, 1.1)}}
	if got := gapFindings(pairs, setting{display: true}); got != nil {
		t.Errorf("%+v", got)
	}
	pairs[2][1] = boxAt("b", 1, 1.3)
	if got := gapFindings(pairs, setting{display: true}); len(got) != 1 {
		t.Errorf("half an em more: %+v", got)
	}
}

// TeX shrank a line of text: a binary sign has no room on either side, as in "T_i-T_j", and none before the end of the line. A sign that
// opens a formula has none in print either, but nothing before it.
func TestShrunkLine(t *testing.T) {
	row := func(first, second float64, chars ...string) []pair {
		pairs := []pair{{boxAt(chars[0], 0, 0), boxAt(chars[0], 0, 0)}, {boxAt(chars[1], 1, 0.5), boxAt(chars[1], 1, 0.5+first)}}
		if len(chars) > 2 {
			pairs = append(pairs, pair{boxAt(chars[2], 2, 1), boxAt(chars[2], 2, 1+first+second)})
		}
		for place := 3; place < len(chars); place++ {
			left := float64(place) / 2
			if place == 4 {
				left += 0.22
			}
			pairs = append(pairs, pair{boxAt(chars[place], place, left), boxAt(chars[place], place, left+first+second)})
		}
		return pairs
	}
	for _, one := range []struct {
		pairs  []pair
		differ bool
	}{
		{row(0.22, 0.22, "a", "−", "b"), false},
		{row(0.22, 0, "a", "×"), true},
		{row(0.22, 0.22, "(", "−", "b"), true},
		{row(0.22, 0.22, "a", "−", "b", "+", "c"), true},
		{row(0, 0.22, "a", "−", "b"), true},
		{row(0.22, 0, "−", "b", "c"), true},
		{row(0.22, 0.22, "a", "c", "b"), true},
	} {
		if got := gapFindings(one.pairs, setting{display: false}); one.differ != (len(got) == 1) {
			t.Errorf("%s: %+v", one.pairs[1][0].Char, got)
		}
	}
}

// The capitals of \mathscr have room behind them that the page's do not need; more than that is lost room.
func TestRoomAfterAScriptCapital(t *testing.T) {
	for font, faults := range map[string]int{"rsfs10": 0, "CMMI10": 1} {
		printed := boxAt("X", 0, 0)
		printed.Font = font
		pairs := []pair{{printed, boxAt("X", 0, 0)}, {boxAt("]", 1, 0.79), boxAt("]", 1, 0.5)}}
		if got := gapFindings(pairs, setting{display: true}); len(got) != faults {
			t.Errorf("%s: %+v", font, got)
		}
	}
}

// The box of a slanted sign ends before its arm in TeX's fonts and behind it in a browser's: the next sign starts at the same place.
func TestRoomAfterASlantedSign(t *testing.T) {
	arm := boxAt("∫", 0, 0)
	arm.End = 0.95
	pairs := []pair{{boxAt("∫", 0, 0), arm}, {boxAt("f", 1, 1.12), boxAt("f", 1, 1.12)}}
	if got := gapFindings(pairs, setting{display: true}); got != nil {
		t.Errorf("%+v", got)
	}
	pairs[1][1] = boxAt("f", 1, 1.7)
	if got := gapFindings(pairs, setting{display: true}); len(got) != 1 {
		t.Errorf("half an em more: %+v", got)
	}
}

// The letters of an exponent may be wider in print than on the page; the room beside it is the same. TeX squeezes a sign after a subscript too.
func TestScriptsBetweenTwoSigns(t *testing.T) {
	small := func(char string, left, right, size float64) *Sign {
		sign := boxAt(char, 9, left)
		sign.Left, sign.Right, sign.Size = left, right, size
		return sign
	}
	row := func(size, shown, after float64) []pair {
		return []pair{{boxAt(")", 0, 0), boxAt(")", 0, 0)}, {small("α", 0.5, 2.5, size), small("α", 0.5, 0.5+shown, size)}, {boxAt("=", 1, 2.6), boxAt("=", 1, 0.6+shown+after)}}
	}
	for _, one := range []struct {
		pairs  []pair
		differ bool
	}{{row(0.5, 1.4, 0), false}, {row(0.5, 1.4, 0.7), true}, {row(0.7, 1.3, 0), true}, {row(0.7, 1.9, 0), false}} {
		if got := gapFindings(one.pairs, setting{display: true}); one.differ != (len(got) == 1) {
			t.Errorf("%+v", got)
		}
	}
	squeezed := []pair{{boxAt("a", 0, 0), boxAt("a", 0, 0)}, {small("i", 0.5, 0.8, 0.7), small("i", 0.5, 0.8, 0.7)}, {boxAt("+", 1, 0.8), boxAt("+", 1, 1.02)},
		{boxAt("b", 2, 1.3), boxAt("b", 2, 1.74)}}
	if got := gapFindings(squeezed, setting{}); len(got) != 0 {
		t.Errorf("a squeezed sum: %+v", got)
	}
	// ½ + i: a fraction has 0.12 em of its own beside it, and no more in a line that TeX squeezed (papers2/0511).
	for before, faults := range map[float64]int{0.18: 0, 0.4: 1} {
		over, under := small("1", 0.9, 1.2, 0.7), small("2", 0.9, 1.2, 0.7)
		for digit, down := range map[*Sign]float64{over: -0.5, under: 0.5} {
			digit.End, digit.Top, digit.Bottom = 1.2, digit.Top+down, digit.Bottom+down
		}
		half := []pair{{boxAt("=", 0, 0), boxAt("=", 0, 0)}, {over, over}, {under, under},
			{boxAt("+", 1, 1.2+before), boxAt("+", 1, 1.6)}, {boxAt("i", 2, 1.7+before), boxAt("i", 2, 2.32)}}
		if got := gapFindings(half, setting{}); len(got) != faults {
			t.Errorf("a sum after a fraction with %.2f em between them: %+v", before, got)
		}
	}
}

// Room that is right although it is not the printed one: between the columns of an align, whose line is wider on the page; before a column
// that stands right in another line; after a label that is wider than what it stands under.
func TestRoomOfColumnsAndLabels(t *testing.T) {
	at := func(char string, left, page, down float64) pair {
		own, shown := boxAt(char, 0, left), boxAt(char, 0, page)
		shown.Set = int(left * 10)
		for _, sign := range []*Sign{own, shown} {
			sign.Line, sign.Top, sign.Bottom = sign.Line+down, sign.Top+down, sign.Bottom+down
		}
		return pair{own, shown}
	}
	columns := []pair{at("a", 0, 0, 0), at("b", 7, 11, 0)}
	if got := gapFindings(columns, setting{display: true, aligned: true}); len(got) != 1 {
		t.Errorf("two signs of one column of an align: %+v", got)
	}
	columns[1][1].Drawn = &DrawnSign{Cell: true}
	if got := gapFindings(columns, setting{display: true, aligned: true}); len(got) != 0 {
		t.Errorf("columns of an align: %+v", got)
	}
	if got := gapFindings(columns, setting{display: true}); len(got) != 1 {
		t.Errorf("two signs of a display: %+v", got)
	}
	entries := []pair{at("a", 2, 2, 0), at("i", 3.5, 3.5, 0), at("b", 2, 1.9, 3), at("o", 3.5, 3.5, 3)}
	entries[2][1].End = 2.1
	if got := gapFindings(entries, setting{display: true}); len(got) != 0 {
		t.Errorf("the entries of cases: %+v", got)
	}
	if got := gapFindings(entries[2:], setting{display: true}); len(got) != 1 {
		t.Errorf("one line: %+v", got)
	}
	label := at("n", 0.6, 0.8, 2)
	label[0].Size, label[1].Size = 0.7, 0.7
	braced := []pair{at(")", 0, 0, 0), label, at(".", 1.1, 1.3, 0)}
	braced[2][1].Start, braced[2][1].End = 1.5, 1.6
	braced[1][1].Left, braced[1][1].Right = 0.8, 1.5
	if got := gapFindings(braced, setting{display: true}); len(got) != 0 {
		t.Errorf("a wide label: %+v", got)
	}
}

// TeX centres a letter that is an operator on the axis (papers3/0782, \stackrel{\rightarrow}{p}).
func TestALetterAsAnOperator(t *testing.T) {
	letter := func(char string, set int, left, line, top, bottom float64) *Sign {
		return &Sign{Char: char, Set: set, Left: left, Right: left + 0.5, Start: left, End: left + 0.5, Top: top, Bottom: bottom, Line: line, Size: 1}
	}
	shown := []*Sign{letter("p", 0, 0, 1, 0.569, 1.194), letter("e", 1, 0.8, 1, 0.569, 1)}
	pairs := func(raised float64) []pair {
		return []pair{{letter("p", 0, 0, 1-raised, 0.569-raised, 1.194-raised), shown[0]}, {letter("e", 1, 0.8, 1, 0.569, 1), shown[1]}}
	}
	if got := placeFindings(pairs(0.13), false, nil); len(got) != 0 {
		t.Errorf("on the axis: %+v", got)
	}
	if got := placeFindings(pairs(0.19), false, nil); len(got) != 1 {
		t.Errorf("higher: %+v", got)
	}
}
