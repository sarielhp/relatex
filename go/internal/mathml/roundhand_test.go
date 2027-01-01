package mathml

import (
	"slices"
	"testing"
)

func roundhand(text string) []PrintedLetter {
	letters := printedIn(text, LetterStyle{Alphabet: "script"})
	for index := range letters {
		letters[index].Roundhand = true
	}
	return letters
}

func TestMarkRoundhand(t *testing.T) {
	const open = `<math xmlns="http://www.w3.org/1998/Math/MathML">`
	script := LetterStyle{Alphabet: "script"}
	for _, test := range []struct {
		name, source string
		printed      []PrintedLetter
		want         string
		lost         []string
	}{
		{"the two alphabets of papers3/0853", `<mi>𝒴</mi><mo>=</mo><msup><mi>𝒴</mi><mi>𝜆</mi></msup>`,
			slices.Concat(printedIn("Y=", script), roundhand("Y"), printedIn("λ", LetterStyle{})),
			`<mi>𝒴</mi><mo>=</mo><msup><mi class="roundhand">𝒴</mi><mi>𝜆</mi></msup>`, nil},
		{"a run, an operator and a bold one", `<mi>𝒜ℬ</mi><mo>ℒ</mo><mi>𝓨</mi>`, roundhand("ABLY"),
			`<mi class="roundhand">𝒜ℬ</mi><mo class="roundhand">ℒ</mo><mi class="roundhand">𝓨</mi>`, nil},
		{"letters in no roundhand font", `<mi>𝒴</mi>`, printedIn("Y", script), `<mi>𝒴</mi>`, nil},
		{"other letters keep out", `<mi>𝑌</mi><mi>𝒴</mi>`, slices.Concat(printedIn("Y", LetterStyle{}), roundhand("Y")),
			`<mi>𝑌</mi><mi class="roundhand">𝒴</mi>`, nil},
		{"a letter less on the page, all prints alike", `<mi>𝒴</mi><mi>ℱ</mi>`, slices.Concat(roundhand("YY"), printedIn("F", script)),
			`<mi class="roundhand">𝒴</mi><mi>ℱ</mi>`, nil},
		{"a letter less on the page, prints of both kinds", `<mi>𝒴</mi>`, slices.Concat(roundhand("Y"), printedIn("Y", script)),
			`<mi>𝒴</mi>`, []string{"Y"}},
		{"both kinds in one token", `<mi>𝒴ℱ</mi>`, slices.Concat(roundhand("Y"), printedIn("F", script)), `<mi>𝒴ℱ</mi>`, []string{"Y"}},
	} {
		root := ParsePaper(open + test.source + "</math>")
		changed, lost := MarkRoundhand(root, test.printed)
		want := written(ParsePaper(open + test.want + "</math>"))
		if got := written(root); got != want || changed != (test.source != test.want) || !slices.Equal(lost, test.lost) {
			t.Errorf("%s: %v %v\n got %s\nwant %s", test.name, changed, lost, got, want)
		}
		if HasRoundhand(want) != (test.source != test.want) {
			t.Errorf("%s: HasRoundhand of %s", test.name, want)
		}
	}
}
