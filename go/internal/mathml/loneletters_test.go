package mathml

import (
	"slices"
	"strings"
	"testing"
)

// boxOf is a \text box as the collector writes it: a row of placed pieces.
func boxOf(pieces ...string) string {
	return `<mpadded width="60pt"><mrow><mpadded voffset="0pt">` + strings.Join(pieces, `</mpadded><mpadded voffset="0pt">`) + `</mpadded></mrow></mpadded>`
}

func faced(face, text string) string {
	return `<mtext data-relatex-face="` + face + `">` + text + `</mtext>`
}

func TestALoneLetterIsASymbolOrText(t *testing.T) {
	plain, bold := LetterStyle{}, LetterStyle{Bold: true}
	sans, mono := LetterStyle{Alphabet: "sans-serif"}, LetterStyle{Alphabet: "monospace"}
	for name, test := range map[string]struct {
		source  string
		printed []PrintedLetter
		want    string
	}{
		"alone in its box": {boxOf(faced("serif bx n", "x")), printedIn("x", bold), `>𝐱</mtext>`},
		"in brackets":      {boxOf("<mtext>(</mtext>", faced("serif bx n", "P"), "<mtext>)</mtext>"), printedIn("P", bold), `>𝐏</mtext>`},
		"among words": {boxOf(faced("serif bx n", "3 "), "<mtext>apples</mtext>"),
			slices.Concat(printedIn("3", bold), printedIn("apples", plain)), `class="bold">3 </mtext>`},
		"part of a word": {boxOf(faced("serif bx n", "R"), "<mtext>ead</mtext>"),
			slices.Concat(printedIn("R", bold), printedIn("ead", plain)), `class="bold">R</mtext>`},
		"a Greek letter among words": {boxOf(faced("serif bx n", "α "), "<mtext>is</mtext>"),
			slices.Concat(printedIn("α", bold), printedIn("is", plain)), `class="bold">α </mtext>`},
		"sans-serif among words": {boxOf("<mtext>of </mtext>", faced("sans-serif m n", "s")),
			slices.Concat(printedIn("of", plain), printedIn("s", sans)), `class="sans">s</mtext>`},
		"typewriter among words": {boxOf("<mtext>by </mtext>", faced("monospace m n", "𝚝")),
			slices.Concat(printedIn("by", plain), printedIn("t", mono)), `class="mono">t</mtext>`},
		"typewriter alone":           {boxOf(faced("monospace m n", "𝚃")), printedIn("T", mono), `>𝚃</mtext>`},
		"bold typewriter":            {boxOf(faced("monospace b n", "𝚚")), printedIn("q", LetterStyle{Alphabet: "monospace", Bold: true}), `class="bold mono">q</mtext>`},
		"bold small capitals":        {boxOf(faced("serif b sc", "d")), printedIn("d", bold), `class="bold">d</mtext>`},
		"a script letter with words": {boxOf(faced("unknown m n", "L"), "<mtext>is</mtext>"), slices.Concat(printedIn("L", LetterStyle{Alphabet: "script"}), printedIn("is", plain)), `>ℒ</mtext>`},
		"beside another box": {boxOf(faced("serif bx n", "x")) + boxOf("<mtext>if</mtext>"),
			slices.Concat(printedIn("x", bold), printedIn("if", plain)), `>𝐱</mtext>`},
	} {
		t.Run(name, func(t *testing.T) {
			root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + test.source + `</math>`)
			_, lost := StyleLetters(root, test.printed)
			if got := written(root); len(lost) > 0 || !strings.Contains(got, test.want) {
				t.Errorf("lost %q, got %s, want %s", lost, got, test.want)
			}
			if again, _ := StyleLetters(root, test.printed); again {
				t.Error("a second pass changed the formula")
			}
		})
	}
}

// 𝒗 is slanted by itself: the class would slant it twice.
func TestAnItalicAlphabetNeedsNoClass(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mtext>𝒗</mtext></math>`)
	if SlantWords(root, printedIn("v", LetterStyle{Bold: true, Italic: true})) {
		t.Errorf("marked: %s", written(root))
	}
}
