package pageverify

import "testing"

// False alarms found on papers of the stores, each with the fault next to it that must still be told.

// The mark of a footnote inside a display stands beside the formula on the page.
func TestTheMarkOfANoteBesideADisplayIsNotLost(t *testing.T) {
	signs := []at{{text: "x", left: 0, line: 1}, {text: "3", left: 0.6, line: 0.6, size: 0.7}}
	page := drawn(signs[0])
	expect(t, compared(printed(signs...), page), "lost", "«3»")
	page.Marks = []string{"4"}
	expect(t, compared(printed(signs...), page), "lost", "«3»")
	page.Marks = []string{"3"}
	silent(t, compared(printed(signs...), page))
	// A number of full size is no mark.
	signs[1].size, signs[1].line = 1, 1
	expect(t, compared(printed(signs...), page), "lost", "«3»")
}

// A label set over a figure: the figure's lines are not the label's.
func TestALineInAGraphicIsOfNoFormula(t *testing.T) {
	under := line(100, 51, 105, 51.4)
	graphic := func(right float64) [][4]float64 {
		return [][4]float64{{90 * spPerBP, 20 * spPerBP, right * spPerBP, 90 * spPerBP}}
	}
	for name, one := range map[string]struct {
		graphics [][4]float64
		want     int
	}{"no graphic": {nil, 1}, "in it": {graphic(150), 0}, "beside it": {graphic(102), 1}, "a small box": {graphic(95), 1}} {
		if got := linesGiven([]glyph{glyphAt(100, 50, 7)}, outsideGraphics([]PageRule{under}, one.graphics)...)[7]; got != one.want {
			t.Errorf("%s: %d lines, want %d", name, got, one.want)
		}
	}
}

func TestABulletOfAnotherFont(t *testing.T) {
	silent(t, compared(printed(at{text: "●", left: 0, line: 1}), drawn(at{text: "•", left: 0, line: 1})))
}

func TestASmallBoxThatScrollsIsToldAsOne(t *testing.T) {
	shown := drawn(at{text: "a", left: 0, line: 1}, at{text: "b", left: 1, line: 1})
	shown.View = &View{Left: -20, Right: 22, Top: 0, Bottom: 25, Small: true}
	found := cutFindings(shown)
	if len(found) != 1 || found[0].kind != "cut" || found[0].text != "«b» is seen only after scrolling the small box around the formula" {
		t.Errorf("%+v", found)
	}
}

// \grave{e}: the accent of the text fonts is over its letter, whichever is set lower.
func TestAGraveAccentIsAnAccent(t *testing.T) {
	letter := at{text: "e", left: 0, line: 1}
	silent(t, compared(printed(at{text: "`", left: 0, line: 0.2, high: 0.2}, letter), drawn(at{text: "`", left: 0, line: 0.1, high: 0.2}, letter)))
	expect(t, compared(printed(at{text: "`", left: 0, line: 0.2, high: 0.2}, letter), drawn(letter)), "lost", "")
}

// \left\lfloor is printed of the pieces of a bracket that has no upper end.
func TestATallFloorIsNoBracket(t *testing.T) {
	letter := at{text: "e", left: 0.6, line: 1.5}
	pieces := func(texts ...string) *PrintedFormula {
		var signs []at
		for index, text := range texts {
			signs = append(signs, at{text: text, left: 0, line: float64(index + 1), high: 1})
		}
		return printed(append(signs, letter)...)
	}
	floor, bracket := drawn(at{text: "⌊", left: 0, line: 3, high: 3}, letter), drawn(at{text: "[", left: 0, line: 3, high: 3}, letter)
	silent(t, compared(pieces("⎢", "⎢", "⎣"), floor))
	silent(t, compared(pieces("⎡", "⎢", "⎣"), bracket))
	expect(t, compared(pieces("⎢", "⎢", "⎣"), bracket), "lost", "⌊")
}

// Two overlines in a row touch in print and make one line there; one of them lost is still told.
func TestTwoOverlinesInARow(t *testing.T) {
	letters := []at{{text: "a", left: 0, line: 2}, {text: "b", left: 0.5, line: 2}, {text: "c", left: 1.1, line: 2}, {text: "d", left: 1.6, line: 2}}
	inPrint, page := printed(letters...), drawn(letters...)
	inPrint.Lines = []Line{{0, 11, 10.4, 11.4, 3}, {10.4, 11, 21, 11.4, 3}}
	page.Lines = []DrawnLine{{Left: 0, Top: 22, Right: 20, Bottom: 23}, {Left: 22, Top: 22.8, Right: 42, Bottom: 23}}
	silent(t, compared(inPrint, page))
	page.Lines = page.Lines[:1]
	expect(t, compared(inPrint, page), "line", "")
	// Three underlines of digits, as in papers4/1108.
	inPrint.Lines = []Line{{0, 26, 5, 26.4, 3}, {5.1, 26, 10.4, 26.4, 3}, {10.6, 26, 21, 26.4, 3}}
	page.Lines = []DrawnLine{{Left: 0, Top: 52, Right: 9, Bottom: 52.8}, {Left: 11, Top: 52, Right: 20, Bottom: 52.8}, {Left: 22, Top: 52, Right: 42, Bottom: 52.8}}
	silent(t, compared(inPrint, page))
	page.Lines = page.Lines[:2]
	expect(t, compared(inPrint, page), "line", "")
}

// inline is a formula of a paragraph, whose lines the page breaks elsewhere.
func inline(signs ...at) DrawnFormula {
	page := drawn(signs...)
	page.Display = false
	return page
}

// The index at the end of a printed line stands nearer to the next line than its letter does.
func TestALineThatEndsWithAnIndex(t *testing.T) {
	inPrint := printed(at{text: "G", left: 40, line: 1}, at{text: "≡", left: 41, line: 1}, at{text: "k", left: 41.8, line: 1.4, size: 0.7}, at{text: "H", left: 0, line: 2.2})
	before := []at{{text: "G", left: 10, line: 1}, {text: "≡", left: 11, line: 1}, {text: "k", left: 11.8, line: 1.4, size: 0.7}}
	silent(t, compared(inPrint, inline(append(before, at{text: "H", left: 12.4, line: 1})...)))
	near := printed(at{text: "G", left: 10, line: 1}, at{text: "≡", left: 11, line: 1}, at{text: "k", left: 11.8, line: 1.4, size: 0.7}, at{text: "H", left: 12.4, line: 1})
	expect(t, compared(near, inline(append(before, at{text: "H", left: 12.4, line: 2.2})...)), "place", "«H»")
}

// The index of a bracket with an exponent begins before the end of the bracket.
func TestTheIndexOfABracketIsNoLimit(t *testing.T) {
	bracket := at{text: ")", left: 0.6, line: 1.5, wide: 0.7, high: 2}
	letter := at{text: "a", left: 0, line: 1}
	inPrint := printed(letter, bracket, at{text: "l", left: 0.7, line: 2.3, size: 0.7})
	silent(t, compared(inPrint, drawn(letter, bracket, at{text: "l", left: 1.3, line: 2.3, size: 0.7})))
}

// \frac13\delta_0: the letter in another size than printed keeps its index.
func TestTheIndexOfALetterInAnotherSize(t *testing.T) {
	inPrint := printed(at{text: "3", left: 0, line: 1.5}, at{text: "δ", left: 0.6, line: 1}, at{text: "0", left: 1.1, line: 1.25, size: 0.7})
	page := []at{{text: "3", left: 0, line: 1.35, size: 0.7}, {text: "δ", left: 0.6, line: 1}}
	for _, own := range compared(inPrint, drawn(append(page, at{text: "0", left: 1.1, line: 1.25, size: 0.7})...)) {
		if own.Kind == "place" {
			t.Errorf("%+v", own)
		}
	}
	expect(t, compared(inPrint, drawn(append(page, at{text: "0", left: 1.1, line: 0.6, size: 0.7})...)), "place", "«0»")
}

// n_{\Sigma^0}: print sets the exponent of the index as large as the index.
func TestTheExponentOfAnIndex(t *testing.T) {
	inPrint := printed(at{text: "n", left: 0, line: 1, size: 0.7}, at{text: "Σ", left: 0.4, line: 1.24, size: 0.5, wide: 0.4}, at{text: "0", left: 0.8, line: 1.1, size: 0.5})
	page := []at{{text: "n", left: 0, line: 1, size: 0.7}, {text: "Σ", left: 0.4, line: 1.24, size: 0.5, wide: 0.4}}
	for _, own := range compared(inPrint, drawn(append(page, at{text: "0", left: 0.8, line: 1, size: 0.4})...)) {
		if own.Kind == "place" {
			t.Errorf("%+v", own)
		}
	}
	expect(t, compared(inPrint, drawn(append(page, at{text: "0", left: 0.8, line: 0.5, size: 0.4})...)), "place", "«0»")
}

// \overrightarrow{\mu}: the arrow over a narrow letter is as wide as its head, and its shaft lies within it.
func TestTheShaftWithinItsArrow(t *testing.T) {
	letter := at{text: "μ", left: 0.3, line: 1}
	inPrint := printed(at{text: "−", left: 0.15, line: 0.3, wide: 0.6, high: 0.1}, at{text: "→", left: 0, line: 0.3, wide: 1, high: 0.4}, letter)
	silent(t, compared(inPrint, drawn(at{text: "→", left: 0, line: 0.3, wide: 1, high: 0.4}, letter)))
	expect(t, compared(inPrint, drawn(letter)), "lost", "→")
}

// \bar{S_z^\infty}: the short bar is centred over the letter and its scripts.
func TestAShortBarOverALetterWithScripts(t *testing.T) {
	signs := []at{{text: "S", left: 0, line: 1, wide: 0.6}, {text: "z", left: 0.75, line: 1.3, size: 0.7, wide: 0.4}, {text: "∞", left: 0.9, line: 0.6, size: 0.7, wide: 0.7}}
	inPrint := printed(append([]at{{text: "¯", left: 0.7, line: 0.1, wide: 0.5, high: 0.1}}, signs...)...)
	page := drawn(signs...)
	page.Lines = []DrawnLine{{Left: 14, Top: 0, Right: 24, Bottom: 0.8}}
	silent(t, compared(inPrint, page))
	page.Lines = nil
	expect(t, compared(inPrint, page), "line", "∞")
}
