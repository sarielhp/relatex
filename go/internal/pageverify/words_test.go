package pageverify

import (
	"strings"
	"testing"
)

// The letters of a word that differ in one way are one finding in the report, and each its own in the list.
func TestAWordInAnotherAlphabetIsToldOnce(t *testing.T) {
	word := []at{{text: "a", left: 0, line: 1}, {text: "n", left: 0.55, line: 1}, {text: "d", left: 1.1, line: 1},
		{text: "x", left: 3, line: 1}}
	inPrint := printed(word...)
	for index := range inPrint.Glyphs {
		inPrint.Glyphs[index].Font = "cmti10"
	}
	found := compared(inPrint, drawn(word...))
	if len(found) != 4 {
		t.Fatalf("want a finding for each letter, got %+v", found)
	}
	text := Summary(found, nil, 1, true)
	for _, want := range []string{"«and» is printed italic, on the page upright", "«x» is printed italic", "2 findings of 1 kind"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q lacks %q", text, want)
		}
	}
}

// The numerator of a small fraction after an exponent is no script of the exponent, though it may stand on its line.
func TestANumeratorAfterAScriptIsNoScript(t *testing.T) {
	signs := []at{{text: "x", left: 0, line: 1}, {text: "a", left: 0.55, line: 0.6, size: 0.7}, {text: "1", left: 1.2, line: 0.6, size: 0.7}}
	inPrint := printed(signs...)
	inPrint.Lines = []Line{{11.5, 7.4, 16, 7.8, 3}}
	page := drawn(signs[0], signs[1], at{text: "1", left: 1.2, line: 0.75, size: 0.7})
	page.Lines = []DrawnLine{{Left: 23, Top: 15.6, Right: 32, Bottom: 16.4}}
	for _, one := range compared(inPrint, page) {
		if one.Kind == "place" {
			t.Errorf("the numerator was taken for a script: %+v", one)
		}
	}
}
