package typstmath

import (
	"slices"
	"testing"
)

// The letter of a word that carries its exponent belongs to the word; an operator's name and a letter by itself keep
// their own ways.
func TestScriptedWord(t *testing.T) {
	for _, test := range []struct{ tokens, want []string }{
		{[]string{"upright(c)", "upright(m)^2"}, []string{`"cm"^2`}},
		{[]string{"upright(P)", "upright(a)", "upright(C)", "upright(O)_2"}, []string{`"PaCO"_2`}},
		{[]string{"upright(m)^2"}, []string{"upright(m)^2"}},
		{[]string{`"log"`, "upright(d)^2"}, []string{`"log"`, "upright(d)^2"}},
		{[]string{`" if "`, "upright(d)^2"}, []string{`" if "`, "upright(d)^2"}},
		{[]string{`"c"`, "m^2"}, []string{`"c"`, "m^2"}},
	} {
		if got := mergeWords(test.tokens); !slices.Equal(got, test.want) {
			t.Errorf("mergeWords(%q) = %q, want %q", test.tokens, got, test.want)
		}
	}
}

// The space printed between the words of a text and a reference in it stands in the string they become; before a formula the blank
// between the two is that space (books/0001, "by (3.24)").
func TestTheSpaceBeforeWordsOfTheSameText(t *testing.T) {
	const by = `<mpadded data-relatex-space="0.333em" depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mtext>by</mtext></mpadded>`
	const tight = `<mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mtext>by</mtext></mpadded>`
	const number = `<mpadded depth="0pt" height="0pt" lspace="13.8pt" voffset="0.000000pt" width="0pt"><mtext>(3.24)</mtext></mpadded>`
	const letter = `<mi>𝑥</mi>`
	for body, want := range map[string]string{
		by + number:    `"by (3.24)"`,
		tight + number: `"by(3.24)"`,
		by + letter:    `"by" x`,
	} {
		if got := new(MathWriter).Convert(`<math><mpadded depth="2pt" height="7pt" width="39pt"><mrow>` + body + `</mrow></mpadded></math>`); got != want {
			t.Errorf("%s\n got %s\nwant %s", body, got, want)
		}
	}
}
