package pageverify

import (
	"slices"
	"testing"
)

// Planted faults of the rules of cuts, distances, arrows, rooms around a frame and lines over signs, and of
// words beside a formula. Places are in ems.

func faultKinds(found []fault) []string {
	var kinds []string
	for _, one := range found {
		kinds = append(kinds, one.kind)
	}
	return kinds
}

func TestSignsCutOffAndAFormulaThatLeavesTheColumn(t *testing.T) {
	shown := drawn(at{text: "a", left: 0, line: 1}, at{text: "b", left: 1, line: 1})
	for name, one := range map[string]struct {
		view *View
		want []string
	}{
		"as it is":  {&View{Left: -20, Right: 60, Top: 0, Bottom: 25}, nil},
		"the top":   {&View{Left: -20, Right: 60, Top: 12, Bottom: 25}, []string{"cut"}},
		"the side":  {&View{Left: -20, Right: 22, Top: 0, Bottom: 25}, []string{"cut"}},
		"scrolling": {&View{Left: -20, Right: 22, Top: 0, Bottom: 25, Scrolls: true}, []string{"scrolls"}},
	} {
		shown.View = one.view
		if got := faultKinds(cutFindings(shown)); !slices.Equal(got, one.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	column := 5.0
	shown.View, shown.Column = nil, &column
	if got := faultKinds(cutFindings(shown)); !slices.Equal(got, []string{"wide"}) {
		t.Errorf("wide: %q", got)
	}
}

func signAt(char string, set int, left, line float64) *Sign {
	return &Sign{Char: char, Set: set, Left: left, Right: left + 0.5, Top: line - 0.7, Bottom: line, Line: line, Size: 1}
}

func TestLinesTooNearAndTooFar(t *testing.T) {
	of := func(second float64) []string {
		return faultKinds(distanceFindings([]pair{{signAt("a", 0, 0, 0), signAt("a", 0, 0, 0)}, {signAt("c", 1, 0, 3), signAt("c", 1, 0, second)}}))
	}
	if near, far, as := of(1.8), of(5), of(3.2); !slices.Equal(near, []string{"rows"}) || !slices.Equal(far, []string{"rows"}) || as != nil {
		t.Errorf("near %q, far %q, as printed %q", near, far, as)
	}
}

func TestALongArrowInTwoPieces(t *testing.T) {
	printedHead, shownHead := signAt("→", 1, 1, 0), signAt("→", 1, 1.5, 0)
	printedHead.Right = 2
	shaft := signAt("−", 2, 1, 0)
	found, others := arrowPieces([]*Sign{shaft}, []pair{{printedHead, shownHead}})
	if !slices.Equal(faultKinds(found), []string{"arrow"}) || len(others) != 0 {
		t.Errorf("pieces %+v, %d others", found, len(others))
	}
	shaft.Left, shaft.Right = 0, 0.5
	if found, others = arrowPieces([]*Sign{shaft}, []pair{{printedHead, shownHead}}); len(found) != 0 || len(others) != 1 {
		t.Errorf("a minus before an arrow: %+v", found)
	}
}

func TestWordsBesideAFormulaAreNotLost(t *testing.T) {
	var lost []*Sign
	for index, char := range []string{"(", "r", "u", "l", "e", ")"} {
		lost = append(lost, signAt(char, index, float64(index), 0))
	}
	if got := spokenBeside(lost, []DrawnSign{{Text: "(rule)"}}); len(got) != 0 {
		t.Errorf("words beside are lost: %q", chars(got))
	}
	if got := spokenBeside(lost, []DrawnSign{{Text: "(rul)"}}); len(got) != 6 {
		t.Errorf("words the page has nowhere: %q", chars(got))
	}
}

func TestAFrameWithoutRoomAndALineOverSigns(t *testing.T) {
	frame := func(room float64) []Line {
		return []Line{{-room - 0.1, -1.5, -room, 1, 0}, {0.5 + room, -1.5, 0.6 + room, 1, 0},
			{-room - 0.1, -0.8 - room, 0.6 + room, -0.7 - room, 0}, {-room - 0.1, room, 0.6 + room, room + 0.1, 0}}
	}
	sign := signAt("a", 0, 0, 0)
	pairs := []pair{{sign, sign}}
	if got := faultKinds(roomFindings(frame(0.4), frame(0.05), pairs)); !slices.Equal(got, []string{"line"}) {
		t.Errorf("no room: %q", got)
	}
	if got := roomFindings(frame(0.4), frame(0.3), pairs); got != nil {
		t.Errorf("room as printed: %+v", got)
	}
	over := func(bottom float64) ownLine { return ownLine{Line{0, bottom - 0.05, 0.5, bottom, 0}, besides{1}} }
	if wrong, ok := overlineFinding(over(-0.85), over(-0.7), pairs); !ok || wrong.kind != "line" {
		t.Errorf("a line that touches: %+v %v", wrong, ok)
	}
	if wrong, ok := overlineFinding(over(-0.85), over(-0.85), pairs); ok {
		t.Errorf("a line as printed: %+v", wrong)
	}
}

// Two minus signs side by side are printed as one line, as a shaft is, and are no arrow (papers5/1407).
func TestTwoMinusSignsAreNoArrow(t *testing.T) {
	printed := &Sign{Char: "−", Right: 1.6, Set: 1}
	first, second := &Sign{Char: "−", Right: 0.8, Set: 1}, &Sign{Char: "−", Left: 0.8, Right: 1.6, Set: 2}
	if found, others := arrowPieces([]*Sign{second}, []pair{{printed, first}}); len(found) != 0 || len(others) != 0 {
		t.Errorf("%v %v", found, others)
	}
}

// The room under a line is that of the letters it is printed over: a prime beside them reaches higher (papers5/1324).
func TestAPrimeBesideALineDoesNotTouchIt(t *testing.T) {
	letter, prime := signAt("v", 0, 0, 0), signAt("′", 1, 0.5, 0)
	prime.Top = letter.Top - 0.3
	pairs := []pair{{letter, letter}, {prime, prime}}
	line := Line{0, letter.Top - 0.17, 0.5, letter.Top - 0.12, 0}
	if wrong, ok := overlineFinding(ownLine{line, besides{1}}, ownLine{line, besides{1, 3}}, pairs); ok {
		t.Errorf("a line as printed: %+v", wrong)
	}
}

// MnSymbol's \hbar is a short stroke set as an accent through an h (papers6/1008).
func TestAnHUnderAShortStrokeIsOneSign(t *testing.T) {
	signs := barred([]*Sign{{Char: "\u0335", Left: 0, Right: 0.4, Size: 1}, {Char: "h", Left: 0.1, Right: 0.6, Top: 0.2, Size: 1}, {Char: "¯", Right: 0.5, Size: 1},
		{Char: "h", Right: 0.6, Top: 0.2, Size: 1}})
	var read string
	for _, sign := range signs {
		read += sign.Char
	}
	if read != "ℏ¯h" {
		t.Errorf("read as %q", read)
	}
}

// The shaft of an arrow is as long as its labels; two minus signs far from each other are two signs (papers4/0942).
func TestShaftsAsLongAsTheirLabels(t *testing.T) {
	for _, test := range []struct {
		second string
		reach  float64
	}{{"→", 7.05}, {"−", 0.8}} {
		signs := []*Sign{{Char: "−", Right: 0.8, Size: 1}, {Char: test.second, Left: 7, Right: 8, Size: 1}}
		if shafts(signs); signs[0].Right != test.reach {
			t.Errorf("%s: the shaft ends at %v, want %v", test.second, signs[0].Right, test.reach)
		}
	}
}

func TestNoArrowGoesOnAcrossADrawing(t *testing.T) {
	glyphs := []glyph{{PrintedGlyph: PrintedGlyph{Text: "=", Left: 10, Right: 18, Top: 20, Bottom: 24}}, {PrintedGlyph: PrintedGlyph{Text: "=", Left: 45, Right: 53, Top: 20, Bottom: 24}},
		{PrintedGlyph: PrintedGlyph{Text: "e", Left: 60, Right: 64, Top: 20, Bottom: 24}}}
	afterDrawings(glyphs, [][6]float64{{20 * spPerBP, 10 * spPerBP, 43 * spPerBP, 26 * spPerBP, 0, 0}})
	if glyphs[0].Drawn || !glyphs[1].Drawn || glyphs[2].Drawn {
		t.Errorf("behind the drawing: %v", glyphs)
	}
	signs := []*Sign{{Char: "=", Right: 1, Size: 1}, {Char: "=", Left: 1.5, Right: 2.3, Size: 1, Behind: true}}
	if shafts(signs); signs[0].Right != 1 {
		t.Errorf("the sign reaches %v", signs[0].Right)
	}
}
