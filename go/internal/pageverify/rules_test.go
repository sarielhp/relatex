package pageverify

import (
	"slices"
	"strings"
	"testing"
)

// at is where a sign stands, in ems: its left end, its line, and its size (1 when 0). wide and high are of
// its box, half an em and 0.7 em when 0.
type at struct {
	text                         string
	left, line, size, wide, high float64
}

func (a at) sized() at {
	if a.size == 0 {
		a.size = 1
	}
	if a.wide == 0 {
		a.wide = 0.5 * a.size
	}
	if a.high == 0 {
		a.high = 0.7 * a.size
	}
	return a
}

// printed is a formula of the signs, in a font of 10 bp.
func printed(signs ...at) *PrintedFormula {
	found := &PrintedFormula{}
	for place, sign := range signs {
		s := sign.sized()
		found.Glyphs = append(found.Glyphs, PrintedGlyph{Text: s.text, Font: "cmr10", Size: 10 * s.size, Left: 10 * s.left, Right: 10 * (s.left + s.wide),
			Top: 10 * (s.line - s.high), Bottom: 10 * s.line, Line: 10 * s.line, Page: 3, Place: place})
	}
	return found
}

// drawn is the same on the page, in a font of 20 pixels.
func drawn(signs ...at) DrawnFormula {
	found := DrawnFormula{ID: "m1", Display: true, Text: "the formula"}
	for _, sign := range signs {
		s := sign.sized()
		found.Signs = append(found.Signs, DrawnSign{Text: s.text, Size: 20 * s.size, Left: 20 * s.left, Right: 20 * (s.left + s.wide),
			Top: 20 * (s.line - s.high), Bottom: 20 * s.line, Line: 20 * s.line})
	}
	return found
}

func compared(inPrint *PrintedFormula, page DrawnFormula) []Finding {
	found := Compare(map[int]*PrintedFormula{1: inPrint}, []DrawnFormula{page}, map[string]int{"m1": 1}, nil).Findings
	return found
}

func expect(t *testing.T, found []Finding, kind, text string) {
	t.Helper()
	if !slices.ContainsFunc(found, func(f Finding) bool { return f.Kind == kind && strings.Contains(f.Text, text) }) {
		t.Errorf("no %s finding with %q in %+v", kind, text, found)
	}
}

func silent(t *testing.T, found []Finding) {
	t.Helper()
	if len(found) != 0 {
		t.Errorf("findings in a page that is as printed: %+v", found)
	}
}

var minus = []at{{text: "a", left: 0, line: 1}, {text: "−", left: 0.7, line: 1}, {text: "b", left: 1.4, line: 1}}

func TestAPageAsPrintedHasNoFinding(t *testing.T) {
	silent(t, compared(printed(minus...), drawn(minus...)))
}

func TestARemovedSignIsLost(t *testing.T) {
	found := compared(printed(minus...), drawn(minus[0], minus[2]))
	expect(t, found, "lost", "«−» is printed and not on the page")
	if found[0].Page != 3 || found[0].Formula != 1 || found[0].ID != "m1" || found[0].Shown != "the formula" {
		t.Errorf("the finding does not name its formula: %+v", found[0])
	}
}

func TestASignThatIsNotPrintedIsAdded(t *testing.T) {
	expect(t, compared(printed(minus[0], minus[2]), drawn(minus...)), "added", "«−» is on the page and not printed")
}

// The limits of a sum, the upper one over it, exchanged with scripts beside it and among each other.
func TestExchangedLimits(t *testing.T) {
	sum := at{text: "∑", left: 0, line: 1.3, wide: 1.4, high: 1.6}
	inPrint := printed(sum, at{text: "n", left: 0.45, line: -0.6, size: 0.7}, at{text: "i", left: 0.45, line: 2.1, size: 0.7})
	silent(t, compared(inPrint, drawn(sum, at{text: "n", left: 0.45, line: -0.6, size: 0.7}, at{text: "i", left: 0.45, line: 2.1, size: 0.7})))
	beside := compared(inPrint, drawn(sum, at{text: "n", left: 1.45, line: 0.3, size: 0.7}, at{text: "i", left: 1.45, line: 1.5, size: 0.7}))
	expect(t, beside, "limits", "under or over it, on the page beside it")
	swapped := compared(inPrint, drawn(sum, at{text: "i", left: 0.45, line: -0.6, size: 0.7}, at{text: "n", left: 0.45, line: 2.1, size: 0.7}))
	if len(swapped) == 0 {
		t.Error("the upper limit under the sum passed")
	}
}

func TestARaisedPartIsOneFinding(t *testing.T) {
	base := at{text: "x", left: 0, line: 1}
	inPrint := printed(base, at{text: "a", left: 0.55, line: 0.6, size: 0.7}, at{text: "b", left: 0.9, line: 0.6, size: 0.7})
	found := compared(inPrint, drawn(base, at{text: "a", left: 0.55, line: 1, size: 0.7}, at{text: "b", left: 0.9, line: 1, size: 0.7}))
	expect(t, found, "place", "after «x»")
	if len(found) != 1 {
		t.Errorf("want one finding, got %+v", found)
	}
}

func TestAMovedRow(t *testing.T) {
	first, second := at{text: "a", left: 0, line: 1}, at{text: "b", left: 0, line: 2.6}
	found := compared(printed(first, at{text: "c", left: 3, line: 1}, second), drawn(first, at{text: "c", left: 3, line: 1}, at{text: "b", left: 0, line: 1.4}))
	expect(t, found, "rows", "a row")
}

func TestASignOutOfItsOrder(t *testing.T) {
	found := compared(printed(minus[0], minus[2]), drawn(minus[0], at{text: "b", left: -1.4, line: 1}))
	expect(t, found, "order", "to the left of it")
}

func TestASmallerLetter(t *testing.T) {
	found := compared(printed(minus[0], minus[2]), drawn(minus[0], at{text: "b", left: 1.4, line: 1, size: 0.7}))
	expect(t, found, "size", "in the same size, on the page smaller")
}

func TestLostBold(t *testing.T) {
	inPrint := printed(at{text: "v", left: 0, line: 1})
	inPrint.Glyphs[0].Font = "cmbx10"
	expect(t, compared(inPrint, drawn(at{text: "v", left: 0, line: 1})), "alphabet", "«v» is printed bold, on the page upright")
	page := drawn(at{text: "v", left: 0, line: 1})
	page.Signs[0].Bold = true
	silent(t, compared(inPrint, page))
}

func TestSmallCapitalsOfAFontThatDoesNotSaySo(t *testing.T) {
	page := drawn(at{text: "i", left: 0, line: 1, high: 0.45})
	page.Signs[0].Caps = true
	silent(t, compared(printed(at{text: "i", left: 0, line: 1, high: 0.45}), page))
	expect(t, compared(printed(at{text: "i", left: 0, line: 1, high: 0.68}), page), "alphabet", "«i» is printed upright, on the page caps")
}

func TestALostLine(t *testing.T) {
	over, under := at{text: "a", left: 0, line: 0.5}, at{text: "b", left: 0, line: 2}
	inPrint := printed(over, under)
	inPrint.Lines = []Line{{0, 8, 5, 8.4, 3}}
	page := drawn(over, under)
	expect(t, compared(inPrint, page), "line", "a line under «a» and over «b» is printed and not on the page")
	page.Lines = []DrawnLine{{Left: 0, Top: 16, Right: 10, Bottom: 17}}
	silent(t, compared(inPrint, page))
	inPrint.Lines = nil
	expect(t, compared(inPrint, page), "line", "is on the page and not printed")
}

// The line that strikes a formula out runs a little over the middle of a letter on one side and a little under it on the other (books/0004).
func TestAStruckFormula(t *testing.T) {
	signs := []at{{text: "j", left: 0, line: 1, high: 0.66}, {text: ">", left: 1, line: 1, high: 0.5}, {text: "0", left: 2, line: 1, high: 0.66}}
	inPrint, page := printed(signs...), drawn(signs...)
	for _, height := range []float64{0.6, 0.7, 0.8} {
		inPrint.Lines = []Line{{0, 7.2, 25, 7.6, 3}}
		page.Lines = []DrawnLine{{Left: 0, Top: 20*height - 0.4, Right: 50, Bottom: 20*height + 0.4}}
		silent(t, compared(inPrint, page))
	}
	page.Lines = []DrawnLine{{Left: 0, Top: 23, Right: 50, Bottom: 24}}
	expect(t, compared(inPrint, page), "line", "a line is printed through «j>0», on the page not through them")
	page.Lines = nil
	expect(t, compared(inPrint, page), "line", "is printed and not on the page")
}

func TestAnAccentOverOtherSigns(t *testing.T) {
	hat := at{text: "ˆ", left: 0, line: 0.6, wide: 1.6, high: 0.2}
	letters := []at{{text: "a", left: 0, line: 1.4}, {text: "b", left: 0.55, line: 1.4}, {text: "c", left: 1.1, line: 1.4}}
	narrow := hat
	narrow.wide = 0.5
	found := compared(printed(append([]at{hat}, letters...)...), drawn(append([]at{narrow}, letters...)...))
	expect(t, found, "accent", "is printed over 3 signs, on the page over 1 sign")
}

func TestALowDelimiterAndAShortArrow(t *testing.T) {
	open := at{text: "(", left: 0, line: 3, high: 3}
	letter := at{text: "a", left: 1, line: 1.5}
	found := compared(printed(open, letter), drawn(at{text: "(", left: 0, line: 2, high: 1}, letter))
	expect(t, found, "delimiter", "«(» is printed 3.0 em high, on the page 1.0 em")
	arrow := at{text: "→", left: 1, line: 1, wide: 3}
	found = compared(printed(arrow), drawn(at{text: "→", left: 1, line: 1, wide: 1}))
	expect(t, found, "arrow", "printed 3.0 em long, on the page 1.0 em")
}

func TestAColumnAlignedOtherwise(t *testing.T) {
	opened, closed := at{text: "(", left: -1, line: 3, high: 3}, at{text: ")", left: 5, line: 3, high: 3}
	top := []at{{text: "a", left: 0, line: 0.8}, {text: "b", left: 0.55, line: 0.8}, {text: "c", left: 1.1, line: 0.8}}
	inPrint := printed(opened, top[0], top[1], top[2], at{text: "d", left: 0, line: 2.2}, closed)
	silent(t, compared(inPrint, drawn(opened, top[0], top[1], top[2], at{text: "d", left: 0, line: 2.2}, closed)))
	found := compared(inPrint, drawn(opened, top[0], top[1], top[2], at{text: "d", left: 1.1, line: 2.2}, closed))
	expect(t, found, "column", "aligned at the left side in print, at the right side on the page")
}

func TestAnEquationNumberOnAnotherLine(t *testing.T) {
	inPrint := printed(at{text: "a", left: 0, line: 1})
	inPrint.Numbers = []PrintedNumber{{"(1)", 10}}
	page := drawn(at{text: "a", left: 0, line: 1})
	label := drawn(at{text: "(1)", left: 20, line: 2.4}).Signs[0]
	label.Label = true
	page.Signs = append(page.Signs, label)
	expect(t, compared(inPrint, page), "number", "the number (1) is printed on the line of «a», on the page 1.4 em below it")
}

// Below a formula as wide as the text a number has no room but there; where it has room beside the formula it stands wrong.
func TestTheNumberOfAFormulaAsWideAsTheText(t *testing.T) {
	inPrint := printed(at{text: "a", left: 0, line: 1})
	inPrint.Numbers = []PrintedNumber{{"(1)", 10}}
	page := drawn(at{text: "a", left: 0, line: 1})
	label := drawn(at{text: "(1)", left: 0, line: 3.4}).Signs[0]
	label.Label = true
	page.Signs = append(page.Signs, label)
	narrow, wide := page.Signs[0].Right+1, page.Signs[0].Right+1000
	page.Column = &narrow
	silent(t, compared(inPrint, page))
	page.Column = &wide
	expect(t, compared(inPrint, page), "number", "the number (1) is printed on the line of «a», on the page 2.4 em below it")
}

// The hat of the first letter comes from another font on the page, whose origin is lower: the number is on the line of the letters.
func TestTheLineOfANumberIsNoAccents(t *testing.T) {
	inPrint := printed(at{text: "ˆ", left: 0, line: 1}, at{text: "Y", left: 0.05, line: 1})
	inPrint.Numbers = []PrintedNumber{{"(1)", 10}}
	page := drawn(at{text: "ˆ", left: 0, line: 0.4}, at{text: "Y", left: 0.05, line: 1})
	label := drawn(at{text: "(1)", left: 20, line: 1}).Signs[0]
	label.Label = true
	page.Signs = append(page.Signs, label)
	for _, found := range compared(inPrint, page) {
		if found.Kind == "number" {
			t.Errorf("%s", found.Text)
		}
	}
}

// A formula that print has in two, the second in none of the page's formulas, is compared as one.
func TestPrintedPartsAreJoined(t *testing.T) {
	whole := drawn(minus...)
	first := printed(minus[0], minus[1])
	second := printed(minus[2])
	second.Glyphs[0].Place = 9
	found := Compare(map[int]*PrintedFormula{1: first, 2: second}, []DrawnFormula{whole}, map[string]int{"m1": 1}, nil).Findings
	silent(t, found)
}

// A glyph the records cannot name may be any sign that is no letter.
func TestAGlyphWithoutANameExcusesAnAddedSign(t *testing.T) {
	inPrint := printed(minus[0], at{text: "\uE000", left: 0.7, line: 1}, minus[2])
	silent(t, compared(inPrint, drawn(minus...)))
}

func TestSpellings(t *testing.T) {
	for text, want := range map[string]string{"≠": "/ =", "𝐯": "v", "‴": "′ ′ ′", "⟶": "→", "⎛": "(", "ϵ": "ϵ", "𝜖": "ϵ", "-": "−", "ﬁ": "f i"} {
		if got := strings.Join(spell(text), " "); got != want {
			t.Errorf("spell(%q) = %q, want %q", text, got, want)
		}
	}
	if alphabetOf("𝐯") != Bold || alphabetOf("ℝ") != Blackboard || alphabetOfFont("cmmib10") != Bold|Italic {
		t.Error("alphabets")
	}
	for font, want := range map[string]Alphabet{"ntxsym": Blackboard, "ntxbsym": Blackboard | Bold, "txsyb": Blackboard, "ntxsy": Script, "txsy": Script,
		"zptmcm7m": Italic, "zptmcmrm": Italic, "eusb10": Script | Bold, "eusm10": Script, "eufb10": Fraktur | Bold} {
		if got := alphabetOfFont(font); got != want {
			t.Errorf("%s prints %v, not %v", font, got, want)
		}
	}
}

func TestPairing(t *testing.T) {
	signs := func(text string) []*Sign {
		var found []*Sign
		for _, r := range text {
			found = append(found, &Sign{Char: string(r)})
		}
		return found
	}
	pairs, lost, added := pairSigns(signs("abcxd"), signs("acbde"))
	if len(pairs) != 4 || strings.Join(chars(lost), "") != "x" || strings.Join(chars(added), "") != "e" {
		t.Errorf("pairs %d, lost %v, added %v", len(pairs), chars(lost), chars(added))
	}
	if got := len(commonPlaces([]string{"a", "b"}, nil)); got != 0 {
		t.Errorf("%d common places with nothing", got)
	}
}

// A line of a paragraph's formula goes on on the next line of print.
func TestABrokenLineIsNoFault(t *testing.T) {
	inPrint := printed(at{text: "a", left: 20, line: 1}, at{text: "b", left: 0, line: 2.2})
	page := drawn(at{text: "a", left: 20, line: 1}, at{text: "b", left: 20.6, line: 1})
	page.Display = false
	silent(t, compared(inPrint, page))
}

// \bar{} names the operator: in print its line is beside no sign, on the page it is longer and reaches over the
// next one.
func TestALineOverNothing(t *testing.T) {
	signs := []at{{text: "x", left: 0, line: 1}, {text: "y", left: 4, line: 1.2}}
	inPrint, page := printed(signs...), drawn(signs...)
	inPrint.Lines = []Line{{Left: 20, Top: 2, Right: 25, Bottom: 2.4, Row: 3}}
	page.Lines = []DrawnLine{{Kind: "line", Left: 50, Top: 4, Right: 88, Bottom: 4.8}}
	silent(t, compared(inPrint, page))
	inPrint.Lines = nil
	expect(t, compared(inPrint, page), "line", "is on the page and not printed")
}
