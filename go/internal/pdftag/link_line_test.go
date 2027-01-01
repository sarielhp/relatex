package pdftag

import (
	"slices"
	"testing"
)

// A one-line link rectangle marks the line whose baseline sits near its bottom: glyphs of another
// line that overlap the rectangle vertically are not its text, even when they are more numerous.
// Two table cells overlap here: leaf b's citation at 379.8 is the line the box marks, while leaf
// a's lines at 373.2 and 383.1 (inside the box's +2 slack) are other cells' text.
func TestLinkMarksTheLineItsRectangleCovers(t *testing.T) {
	above := linkLine("ained o", 10, 373.2)
	line := linkLine("Pavlou", 10, 379.8)
	below := linkLine("xpand", 10, 383.1)
	glyphs := append(append(slices.Clone(above), line...), below...)
	leaves := make([]string, 0, len(glyphs))
	for range above {
		leaves = append(leaves, "a")
	}
	for range line {
		leaves = append(leaves, "b")
	}
	for range below {
		leaves = append(leaves, "a")
	}
	tagger := linkTagger(glyphs, leaves, map[string]string{"a": "P", "b": "TD"})
	rect := bounds{9.5, 372.74, 16.5, 382.75}
	element := tagger.bindLink(1, []bounds{rect})
	if element == nil || element.leaf != "b#a0" {
		t.Fatalf("link %+v, want the leaf of the line the box covers", element)
	}
	for index, glyph := range glyphs {
		want := "a"
		if index >= len(above) && index < len(above)+len(line) {
			want = "b#a0"
		}
		if got := tagger.binding.leafOf[glyphRef{1, index}]; got != want {
			t.Errorf("glyph %q %d: leaf %q, want %q", glyph.text, index, got, want)
		}
	}
}

// The box of "(iii)" is as high as its line, and a tall bracket of the formula in the next line begins in it (books/0007, page 254): the
// link holds the text that fills its box. A link over a formula stays one, whatever line of text its box reaches.
func TestLinkHoldsTheTextThatFillsItsBox(t *testing.T) {
	for _, test := range []struct {
		formula string
		link    bool
	}{{"|", true}, {"xyzxy", false}} {
		line, formula := linkLine("(iii)", 0, 100), linkLine(test.formula, 0, 107)
		for _, glyphs := range [][]paintedGlyph{line, formula} {
			for index := range glyphs {
				glyphs[index].baseline[0], glyphs[index].advance = float64(5*index), 5
			}
		}
		glyphs := append(slices.Clone(line), formula...)
		leaves := append(sameLeaves(line, "p"), sameLeaves(formula, "f")...)
		tagger := linkTagger(glyphs, leaves, map[string]string{"p": "P", "f": "Formula"})
		element := tagger.bindLink(1, []bounds{{-1, 87, 26, 109}})
		if (element != nil) != test.link {
			t.Fatalf("%q in the box: link %+v", test.formula, element)
		}
		for index := range glyphs {
			want := leaves[index]
			if test.link && want == "p" {
				want = "p#a0"
			}
			if got := tagger.binding.leafOf[glyphRef{1, index}]; got != want {
				t.Errorf("%q in the box, glyph %d: leaf %q, want %q", test.formula, index, got, want)
			}
		}
	}
}

// "Lemma 13.1.2" with its page number set low behind it, a formula (books/0004): the box is as deep as that number, and the link holds the
// words. A formula of the next line, or with a sign of another line before it, does not end the words.
func TestLinkHoldsTheWordsBeforeAFormula(t *testing.T) {
	for name, test := range map[string]struct {
		from    float64 // where the formula begins
		between bool
		room    float64 // behind the formula, in the box
		link    bool
	}{"behind the words": {25, false, 0, true}, "in the next line": {0, false, 0, false}, "a sign between": {25, true, 0, false},
		"with the room behind a script": {25, false, 1.1, true}, "with a word's room": {25, false, 3, false}} {
		words, formula := linkLine("Lemma", 0, 100), linkLine("p116", 0, 106)
		for index := range words {
			words[index].baseline[0], words[index].advance = float64(5*index), 5
		}
		for index := range formula {
			formula[index].baseline[0], formula[index].advance = test.from+float64(4*index), 4
		}
		glyphs, leaves := slices.Clone(words), sameLeaves(words, "p")
		if test.between {
			glyphs, leaves = append(glyphs, linkLine("x", 0, 200)...), append(leaves, "q")
		}
		glyphs, leaves = append(glyphs, formula...), append(leaves, sameLeaves(formula, "f")...)
		tagger := linkTagger(glyphs, leaves, map[string]string{"p": "P", "q": "P", "f": "Formula"})
		element := tagger.bindLink(1, []bounds{{-1, 90, 42 + test.room, 109}})
		if (element != nil) != test.link {
			t.Fatalf("%s: link %+v", name, element)
		}
		for index := range words {
			if got := tagger.binding.leafOf[glyphRef{1, index}]; test.link && got != "p#a0" {
				t.Errorf("%s, glyph %d: leaf %q", name, index, got)
			}
		}
	}
}

// A box whose bottom stops just above the text's baseline holds no baseline itself: it is no
// one-line box and keeps the line it sits above, in its +2 slack (the case the slack exists for).
func TestLinkKeepsTheLineItsBoxSitsAbove(t *testing.T) {
	glyphs := linkLine("Pavlou", 10, 100)
	tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
	element := tagger.bindLink(1, []bounds{{9.5, 92, 16.5, 99}})
	if element == nil || element.leaf != "p#a0" || element.first != (glyphRef{1, 0}) {
		t.Fatalf("link %+v, want the line in the box's slack", element)
	}
	for index, glyph := range glyphs {
		if got := tagger.binding.leafOf[glyphRef{1, index}]; got != "p#a0" {
			t.Errorf("glyph %q %d: leaf %q, want the link", glyph.text, index, got)
		}
	}
}

// The box ends a margin right of the link's text, inside the bracket that follows it: the bracket stays the paragraph's, and
// so does the letter before a note mark, whose box begins in it. A glyph set into the page's margin, a bracket at a
// line's beginning or a full stop at its end, sticks out of its link's box and is the link's. Each glyph is 5 bp wide.
func TestLinkHoldsNoNeighbourItsMarginReaches(t *testing.T) {
	for _, test := range []struct {
		text         string
		left, right  float64
		first, count int
	}{
		{"see[14].", 19, 31, 4, 2},
		{"it1.", 9, 16, 2, 1},
		{"(2011)", 1.2, 31, 0, 6},
		{"www.", -1, 17.8, 0, 4},
		{"W.", 0.6, 6, 0, 1},
	} {
		glyphs := linkLine(test.text, 0, 100)
		for index := range glyphs {
			glyphs[index].baseline[0], glyphs[index].advance = float64(5*index), 5
		}
		tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
		if tagger.bindLink(1, []bounds{{test.left, 93, test.right, 103}}) == nil {
			t.Errorf("%s: no link", test.text)
			continue
		}
		for index := range glyphs {
			want := "p"
			if index >= test.first && index < test.first+test.count {
				want = "p#a0"
			}
			if got := tagger.binding.leafOf[glyphRef{1, index}]; got != want {
				t.Errorf("%s, glyph %d: leaf %q, want %q", test.text, index, got, want)
			}
		}
	}
}

// TestLinkOfATextWithoutWidth: the box of a title's note mark is two margins wide. The mark painted at its middle is the
// link's, with a second letter of it; the comma set over it and the digit before it are not.
func TestLinkOfATextWithoutWidth(t *testing.T) {
	for _, test := range []struct {
		mark string
		link string
	}{{"∗", "∗"}, {"ab", "ab"}} {
		glyphs := linkLine("a3"+test.mark+",D", 0, 100)
		for index, x := range []float64{0, 5} {
			glyphs[index].baseline[0], glyphs[index].advance = x, 5
		}
		for index := 2; index < len(glyphs); index++ {
			glyphs[index].advance = 5
			glyphs[index].baseline = [2]float64{float64(5 * index), 96}
		}
		glyphs[len(glyphs)-2].baseline = [2]float64{10, 100}
		glyphs[len(glyphs)-1].baseline = [2]float64{15, 100}
		tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
		read := ""
		if tagger.bindLink(1, []bounds{{9, 90, 11, 103}}) != nil {
			for index, glyph := range glyphs {
				if tagger.binding.leafOf[glyphRef{1, index}] == "p#a0" {
					read += glyph.text
				}
			}
		}
		if read != test.link {
			t.Errorf("the link holds %q, want %q", read, test.link)
		}
	}
}

// TestLinkHoldsItsRaisedEnds: raised letters at either end of a link's text lie in its box, above the line it marks; the
// raised mark behind the box is not the link's.
func TestLinkHoldsItsRaisedEnds(t *testing.T) {
	glyphs := linkLine("abLeecd", 0, 100)
	for index := range glyphs {
		glyphs[index].baseline[0], glyphs[index].advance = float64(5*index), 5
		if index < 2 || index > 4 {
			glyphs[index].baseline[1] = 95
		}
	}
	tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
	tagger.bindLink(1, []bounds{{4, 90, 31, 102}})
	for index, glyph := range glyphs {
		want := "p#a0"
		if index == 0 || index == 6 {
			want = "p"
		}
		if got := tagger.binding.leafOf[glyphRef{1, index}]; got != want {
			t.Errorf("glyph %q: leaf %q, want %q", glyph.text, got, want)
		}
	}
}

// TestLinkInTurnedText: in a table's head turned by a right angle a link holds the digits its box marks along the text's
// own direction, not the brackets its margin reaches, and not the line beside it.
func TestLinkInTurnedText(t *testing.T) {
	for _, turn := range [][2]float64{{0, -1}, {0, 1}, {-1, 0}} {
		var glyphs []paintedGlyph
		at := func(along, across float64) [2]float64 {
			return [2]float64{300 + float64(along*turn[0]) - float64(across*turn[1]), 300 + float64(along*turn[1]) + float64(across*turn[0])}
		}
		for line, text := range []string{"above", "a[40]"} {
			for index, r := range text {
				glyphs = append(glyphs, paintedGlyph{text: string(r), baseline: at(float64(5*index), float64(10*line)), advance: 5 * turn[0], fall: 5 * turn[1]})
			}
		}
		tagger := linkTagger(glyphs, sameLeaves(glyphs, "h"), map[string]string{"h": "TH"})
		a, b := at(9, 2), at(21, 13)
		tagger.bindLink(1, []bounds{{min(a[0], b[0]), min(a[1], b[1]), max(a[0], b[0]), max(a[1], b[1])}})
		read := ""
		for index, glyph := range glyphs {
			if tagger.binding.leafOf[glyphRef{1, index}] == "h#a0" {
				read += glyph.text
			}
		}
		if read != "40" {
			t.Errorf("turned to %v the link holds %q", turn, read)
		}
	}
}
