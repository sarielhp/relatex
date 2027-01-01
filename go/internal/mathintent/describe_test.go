package mathintent

import (
	"strings"
	"testing"
)

func TestDescribe(t *testing.T) {
	for _, tc := range []struct {
		name Concept
		args []string
		want string
	}{
		{Transpose, []string{"Y"}, "the transpose of Y"},
		{Power, []string{"$2", "T"}, "$2 to the power T"},
		{Probability, nil, "the probability"},
		{Expectation, []string{"X", "ℚ"}, "the expectation of X under ℚ"},
		{FunctionApplication, []string{"T"}, "the function T"},
		{FunctionApplication, []string{"T", "x", "y"}, "the function T applied to x, with y"},
		{Restriction, []string{"f", " "}, "f restricted to (missing)"},
		{PartialDerivative, []string{"f"}, "the partial derivative of f"},
		{PartialDerivative, []string{"f", "x"}, "the partial derivative of f with respect to x"},
		{NamedSymbol, nil, "P^♯ is a single symbol; its index or mark is a label, not an operation"},
		{NamedSpace, []string{"P"}, "a space denoted P^♯; ♯ is an index, not a power"},
		{SobolevSpace, []string{"Ω", "1"}, "the Sobolev space P^♯ on Ω"},
		{Concept("unheard"), nil, "unheard"},
	} {
		if got := Describe(tc.name, "P^♯", tc.args); got != tc.want {
			t.Errorf("Describe(%s, %v) = %q, want %q", tc.name, tc.args, got, tc.want)
		}
	}
	if got := Describe(SobolevSpace, "H^1(Ω)", []string{"Ω"}); got != "the Sobolev space H^1 on Ω" {
		t.Errorf("Sobolev space: %q", got)
	}
	for text, want := range map[string]bool{"A": true, "2": true, "∞": true, ",": false, "*": false, "": false} {
		if Reads(text) != want {
			t.Errorf("Reads(%q) = %v", text, !want)
		}
	}
	for _, spec := range append(Vocabulary(), Extended()...) {
		if got := Describe(spec.Name, "p", []string{"a", "b", "c"}[:min(max(spec.Min, 0), 3)]); strings.Contains(got, "$") {
			t.Errorf("Describe(%s) leaves a mark: %q", spec.Name, got)
		}
	}
}
