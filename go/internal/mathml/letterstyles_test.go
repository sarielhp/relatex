package mathml

import (
	"slices"
	"strings"
	"testing"
)

// printedIn are the characters of a text in one style.
func printedIn(text string, style LetterStyle) []PrintedLetter {
	letters := []PrintedLetter{}
	for _, character := range text {
		letters = append(letters, PrintedLetter{Text: string(character), Style: style})
	}
	return letters
}

func TestStyleLetters(t *testing.T) {
	plain, bold := LetterStyle{}, LetterStyle{Bold: true}
	script, boldScript := LetterStyle{Alphabet: "script"}, LetterStyle{Alphabet: "script", Bold: true}
	double, sans := LetterStyle{Alphabet: "double-struck"}, LetterStyle{Alphabet: "sans-serif"}
	for _, test := range []struct {
		name, source string
		printed      []PrintedLetter
		want         string
		lost         []string
	}{
		{"a bold vector", `<msub><mi mathvariant="normal">r</mi><mi>𝑖</mi></msub>`,
			slices.Concat(printedIn("r", bold), printedIn("i", plain)), `<msub><mi>𝐫</mi><mi>𝑖</mi></msub>`, nil},
		{"one of two equal letters", `<mi>𝑥</mi><mo>=</mo><mi mathvariant="normal">x</mi>`,
			slices.Concat(printedIn("x=", plain), printedIn("x", bold)), `<mi>𝑥</mi><mo>=</mo><mi>𝐱</mi>`, nil},
		{"a bold calligraphic letter", `<mi mathvariant="normal">G</mi>`, printedIn("G", boldScript), `<mi>𝓖</mi>`, nil},
		{"a blackboard letter outside the block", `<mi mathvariant="normal">R</mi>`, printedIn("R", double), `<mi>ℝ</mi>`, nil},
		{"a bold ell", `<mi>ℓ</mi>`, printedIn("ℓ", bold), `<mi>𝓵</mi>`, nil},
		{"an ell", `<mi>ℓ</mi>`, printedIn("ℓ", plain), `<mi>ℓ</mi>`, nil},
		{"the real part", `<mi>ℛ</mi>`, printedIn("ℜ", script), `<mi>ℜ</mi>`, nil},
		{"the number is printed last", `<mtable><mtr><mtd intent=":equation-label"><mtext>(1)</mtext></mtd><mtd><mn>1</mn></mtd></mtr></mtable>`,
			slices.Concat(printedIn("1", bold), printedIn("(1)", plain)),
			`<mtable><mtr><mtd intent=":equation-label"><mtext>(1)</mtext></mtd><mtd><mn>𝟏</mn></mtd></mtr></mtable>`, nil},
		{"a number printed with the formula", `<mi>𝑟</mi><mo>−</mo><mi>𝑎</mi><mi mathvariant="normal">r</mi>`,
			slices.Concat(printedIn("r", LetterStyle{Bold: true, Italic: true}), printedIn("−ar(3)", plain)), `<mi>𝒓</mi><mo>−</mo><mi>𝑎</mi><mi mathvariant="normal">r</mi>`, nil},
		{"a number printed before the formula", `<mi mathvariant="normal">r</mi><mi>𝑟</mi>`,
			slices.Concat(printedIn("(3)", plain), printedIn("r", bold), printedIn("r", plain)), `<mi>𝐫</mi><mi>𝑟</mi>`, nil},
		{"bold letters more than written are no number", `<mi>𝑟</mi><mi mathvariant="normal">r</mi>`,
			slices.Concat(printedIn("r", bold), printedIn("r", plain), printedIn("r", bold)), `<mi>𝑟</mi><mi mathvariant="normal">r</mi>`, []string{"r", "r"}},
		{"one bold letter of text", `<mtext>I</mtext>`, printedIn("I", bold), `<mtext>𝐈</mtext>`, nil},
		{"a typewriter word", `<mtext>𝚜𝚒𝚣𝚎</mtext>`, printedIn("size", LetterStyle{Alphabet: "monospace"}), `<mtext class="mono">size</mtext>`, nil},
		{"letters of an alphabet in text", `<mtext>gl</mtext>`, printedIn("gl", LetterStyle{Alphabet: "fraktur"}), `<mi>𝔤𝔩</mi>`, nil},
		{"a bold word", `<mtext>SHM</mtext>`, printedIn("SHM", bold), `<mtext class="bold">SHM</mtext>`, nil},
		{"a sans-serif word", `<mtext>for all</mtext>`, printedIn("for all", sans), `<mtext class="sans">for all</mtext>`, nil},
		{"a word in two styles is lost", `<mtext>ab</mtext>`, slices.Concat(printedIn("a", bold), printedIn("b", plain)), `<mtext>ab</mtext>`, []string{"a"}},
		{"no such letter in Unicode", `<mi mathvariant="normal">α</mi>`, printedIn("α", script), `<mi mathvariant="normal">α</mi>`, []string{"α"}},
		{"a letter more than printed", `<mi>𝑎</mi><mi>𝑎</mi>`, printedIn("a", bold), `<mi>𝑎</mi><mi>𝑎</mi>`, []string{"a"}},
		{"another order, two styles", `<mi>𝑎</mi><mi mathvariant="normal">a</mi><mi>𝑏</mi>`,
			slices.Concat(printedIn("b", plain), printedIn("a", bold), printedIn("a", plain)),
			`<mi>𝑎</mi><mi mathvariant="normal">a</mi><mi>𝑏</mi>`, []string{"a"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + test.source + `</math>`)
			before := written(root)
			changed, lost := StyleLetters(root, test.printed)
			if got := written(root); !strings.Contains(got, test.want) {
				t.Errorf("got %s, want %s", got, test.want)
			}
			if changed != (written(root) != before) {
				t.Errorf("changed = %v", changed)
			}
			if !slices.Equal(lost, test.lost) {
				t.Errorf("lost = %q, want %q", lost, test.lost)
			}
			if again, _ := StyleLetters(root, test.printed); again {
				t.Error("a second pass changed the formula")
			}
		})
	}
}

func written(root *Node) string {
	var builder strings.Builder
	writeNode(&builder, root)
	return builder.String()
}
