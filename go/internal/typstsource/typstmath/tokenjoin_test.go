package typstmath

import (
	"fmt"
	"testing"
)

func TestJoinTokens(t *testing.T) {
	for _, test := range []struct {
		tokens []string
		want   string
	}{
		{[]string{"42", "thick", `"GV"`, `\/`, `"m"`}, `42 thick "GV"\/"m"`},
		{[]string{"100", "thick", "mu", `"m"`}, `100 thick mu"m"`},
		{[]string{"x_1", `" if "`, "y", "in", "A"}, `x_1" if "y in A`},
		{[]string{`"max"`, "(", "a", ")"}, `"max"( a )`},
		{[]string{"a", "=", `"dim"`, "times", `"rank"`}, `a = "dim" times "rank"`},
		{[]string{`"one"`, `"two"`}, `"one" "two"`},
		{[]string{"x", `italic("is")`, "y"}, `x italic("is")y`},
		{[]string{`bold("a")`, "(", "x", ")"}, `bold("a") ( x )`},
		{[]string{"x", "y"}, "x y"},
	} {
		if got := joinTokens(test.tokens, false); got != test.want {
			t.Errorf("joinTokens(%q) = %q, want %q", test.tokens, got, test.want)
		}
	}
}

// The blank at the edge of a text box is not recorded: \text{if } k keeps Typst's.
func TestBoxedWordsKeepTheirBlank(t *testing.T) {
	convertMathml(t, `<math><mpadded width="9.1pt"><mrow><mpadded data-relatex-space="0.333em" width="0pt"><mtext>if</mtext></mpadded></mrow></mpadded><mi>k</mi></math>`, `"if" k`)
	convertMathml(t, `<math><mi>μ</mi><mi mathvariant="normal">m</mi><mi mathvariant="normal">m</mi></math>`, `mu"mm"`)
}

// The space LaTeX leaves between a closing bracket and an operator stands before one that Typst writes as a word.
func TestSpaceBeforeANamedOperator(t *testing.T) {
	const bracketed = `<math><mo stretchy="false">(</mo><mi>x</mi><mo rspace="%s" stretchy="false">)</mo><mrow><mi>Tr</mi></mrow><mi>V</mi></math>`
	for rspace, want := range map[string]string{"0.167em": `( x ) thin "Tr"V`, "0": `( x )"Tr"V`} {
		if got := (&MathWriter{}).Convert(fmt.Sprintf(bracketed, rspace)); got != want {
			t.Errorf("rspace %s: %q, want %q", rspace, got, want)
		}
	}
}

// A name stands against a group of brackets, whose space LaTeX prints as a token of its own; a word of another face keeps its blank, for
// italic("a")( x ) would be a call.
func TestNameBeforeABracketGroup(t *testing.T) {
	for _, test := range []struct{ first, second, want string }{
		{`"diam"`, "( P )", ""},
		{`"Vol"`, "attach(( B ), t: 2)", ""},
		{`"area"`, "lr(size: #1.2em, [ Q ])", ""},
		{`"Vol"`, "attach(x, t: 2)", " "},
		{`italic("a")`, "( x )", " "},
	} {
		if got := between(test.first, test.second, false); got != test.want {
			t.Errorf("between %s and %s: %q, want %q", test.first, test.second, got, test.want)
		}
	}
}
