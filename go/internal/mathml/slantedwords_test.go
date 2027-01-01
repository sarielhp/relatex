package mathml

import (
	"slices"
	"strings"
	"testing"
)

func TestWordsInTheItalicOfATheorem(t *testing.T) {
	plain, italic := LetterStyle{}, LetterStyle{Italic: true}
	source := `<mi>𝑥</mi><mtext> if </mtext><mn>1</mn>`
	for name, test := range map[string]struct {
		printed []PrintedLetter
		want    bool
	}{
		"italic words":      {slices.Concat(printedIn("x", italic), printedIn("if", italic), printedIn("1", plain)), true},
		"upright words":     {slices.Concat(printedIn("x", italic), printedIn("if", plain), printedIn("1", plain)), false},
		"half a word":       {slices.Concat(printedIn("xi", italic), printedIn("f1", plain)), false},
		"other letters":     {slices.Concat(printedIn("xif", italic), printedIn("12", plain)), true},
		"a sans-serif word": {slices.Concat(printedIn("x", italic), printedIn("if", LetterStyle{Alphabet: "sans-serif", Italic: true}), printedIn("1", plain)), false},
	} {
		root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + source + `</math>`)
		changed := SlantWords(root, test.printed)
		if got := strings.Contains(written(root), `<mtext class="italic"> if </mtext>`); got != test.want || changed != test.want {
			t.Errorf("%s: marked %v, changed %v, want %v: %s", name, got, changed, test.want, written(root))
		}
		if SlantWords(root, test.printed) {
			t.Errorf("%s: marked twice", name)
		}
	}
}

// The number of a flush-left equation is printed with the formula and is no part of it (papers4/0935).
func TestWordsBesideTheNumberOfTheEquation(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>0</mn><mtext>as</mtext></math>`)
	printed := []PrintedLetter{{Text: "(1.7)"}, {Text: "0"}, {Text: "as", Style: LetterStyle{Italic: true}}}
	if !SlantWords(root, printed) || !strings.Contains(root.string(), "as") || root.Children[len(root.Children)-1].Attr("class") != ItalicClass {
		t.Error("the word after the number is not italic")
	}
}

// A word is told by itself where the printed letters are not all those of the formula, and a slanted sans-serif word is slanted.
func TestSlantedWordsBesideUnknownLetters(t *testing.T) {
	italic, sans := LetterStyle{Italic: true}, LetterStyle{Alphabet: "sans-serif", Italic: true}
	for name, test := range map[string]struct {
		source  string
		printed []PrintedLetter
		want    string
	}{
		"italic":        {`<mi>x</mi><mtext>for all</mtext>`, []PrintedLetter{{Text: "h"}, {Text: "for", Style: italic}, {Text: "all", Style: italic}}, "italic"},
		"upright":       {`<mi>x</mi><mtext>for all</mtext>`, []PrintedLetter{{Text: "h"}, {Text: "for"}, {Text: "all"}}, ""},
		"once of twice": {`<mi>x</mi><mtext>if</mtext>`, []PrintedLetter{{Text: "h"}, {Text: "if", Style: italic}, {Text: "if"}}, ""},
		"not printed":   {`<mi>x</mi><mtext>if</mtext>`, []PrintedLetter{{Text: "h", Style: italic}}, ""},
		"slanted sans":  {`<mtext class="sans">FR</mtext>`, []PrintedLetter{{Text: "FR", Style: sans}}, "sans italic"},
	} {
		root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + test.source + `</math>`)
		SlantWords(root, test.printed)
		if got := root.Children[len(root.Children)-1].Attr("class"); got != test.want {
			t.Errorf("%s: class %q, want %q", name, got, test.want)
		}
	}
}
