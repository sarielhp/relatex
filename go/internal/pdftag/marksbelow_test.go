package pdftag

import "testing"

func TestMarkUnder(t *testing.T) {
	letter := func(text string, size float64) paintedGlyph {
		return paintedGlyph{text: text, baseline: [2]float64{100, 200}, advance: size / 2, size: size}
	}
	for _, test := range []struct {
		letter, sign string
		x, y, size   float64
		want         rune
	}{
		{"a", ".", 101.1, 202.1, 10, '\u0323'},
		{"s", ",", 101, 201.3, 10, '\u0326'},
		{"k", ",", 101.6, 201.3, 10, '\u0327'},
		{"d", "¯", 100, 203, 10, '\u0331'},
		{"l", "¸", 100.5, 200, 10, '\u0327'},
		{"l", "¸", 104, 200, 10, 0},            // of the next letter
		{"a", ".", 105, 200, 10, 0},            // the end of a sentence
		{"a", ",", 105.2, 202, 10, 0},          // a sign beside the letter, in a line set lower
		{"a", ".", 101, 212, 10, 0},            // of the next line
		{"s", ",", 100.4, 200.66, 5, '\u0326'}, // measured: \textcommabelow, \d and \b in small and large type
		{"s", ",", 100.5, 200.93, 7, '\u0326'},
		{"y", ".", 104, 209.5, 24.88, '\u0323'},
		{"k", "¯", 100, 218.3, 24.88, '\u0331'},
		{"g", "¯", 100, 209.28, 10, '\u0331'},
		{"y", "¯", 100, 223.1, 24.88, '\u0331'},
		{"a", "b", 101, 202, 10, 0},
	} {
		if got := markUnder(letter(test.letter, test.size), paintedGlyph{text: test.sign, baseline: [2]float64{test.x, test.y}, advance: 2.8}); got != test.want {
			t.Errorf("%s under %s at %v, %v is %U, want %U", test.sign, test.letter, test.x, test.y, got, test.want)
		}
	}
}

// Vi\d{\^e}t: the circumflex, the e and the full stop are one letter of the model.
func TestComposeAccentOverAndMarkUnder(t *testing.T) {
	glyphs := []paintedGlyph{
		{text: "i", baseline: [2]float64{97, 200}, advance: 2.8, size: 10},
		{text: "ˆ", baseline: [2]float64{99.7, 200}, advance: 5, size: 10},
		{text: "e", baseline: [2]float64{100, 200}, advance: 4.4, size: 10},
		{text: ".", baseline: [2]float64{100.8, 202.1}, advance: 2.8, size: 10},
		{text: "t", baseline: [2]float64{104.4, 200}, advance: 3.9, size: 10},
	}
	var read []readRune
	for index, glyph := range glyphs {
		read = append(read, readRune{r: []rune(glyph.text)[0], ref: glyphRef{1, index}, single: true})
	}
	composed, _ := composeAccents(map[int][]paintedGlyph{1: glyphs}, read, "ông việt đi")
	if got := string(plainRunes(composed)); got != "iệt" {
		t.Errorf("composed %q", got)
	}
}
