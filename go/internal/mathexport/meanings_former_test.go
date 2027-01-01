package mathexport

import (
	"strings"
	"testing"
)

const (
	formerNotin = `<mspace width="0.278em"/><mrow><mo>/</mo><mo>∈</mo></mrow><mspace width="0.278em"/>`
	squareOfA   = `<msup><mi>A</mi><mi>T</mi></msup>`
)

func TestFormerFormulaPlace(t *testing.T) {
	const head = `<math xmlns="http://www.w3.org/1998/Math/MathML">`
	root := `<mroot><mi>x</mi>` + squareOfA + `</mroot>`
	for name, test := range map[string]struct{ was, now, path, want string }{
		"beside a relation": {squareOfA + formerNotin + `<mi>B</mi>`, squareOfA + `<mo>∉</mo><mi>B</mi>`, "0", "0"},
		"after it":          {`<mi>B</mi>` + formerNotin + squareOfA, `<mi>B</mi><mo>∉</mo>` + squareOfA, "4", "2"},
		"the second of two": {squareOfA + formerNotin + squareOfA, squareOfA + `<mo>∉</mo>` + squareOfA, "4", "2"},
		"in a root":         {`<mrow>` + squareOfA + `</mrow><msqrt><mi>x</mi></msqrt>`, root, "0.0", "0.1"},
		"one of two, one in a root": {
			`<mrow>` + squareOfA + `</mrow><msqrt>` + squareOfA + `</msqrt>`,
			`<mroot>` + squareOfA + squareOfA + `</mroot>`, "0.0", "",
		},
		"rewritten itself": {`<mrow><mi>a</mi>` + formerNotin + `</mrow>`, `<mrow><mi>a</mi><mo>∉</mo></mrow>`, "0", ""},
		"no such part":     {`<mi>a</mi>`, `<mi>a</mi>`, "7", ""},
		"the whole":        {`<mi>a</mi>` + formerNotin, `<mi>a</mi><mo>∉</mo>`, "", ""},
	} {
		former := FormerFormula{Was: ParsePaper(head + test.was + `</math>`), Now: ParsePaper(head + test.now + `</math>`)}
		if got, ok := former.Place(test.path); got != test.want || ok != (test.want != "") {
			t.Errorf("%s: %q %v, want %q", name, got, ok, test.want)
		}
	}
}

func TestCarryMeanings(t *testing.T) {
	const head = `<math xmlns="http://www.w3.org/1998/Math/MathML">`
	document := map[string]any{
		"nodes":   map[string]any{"m": map[string]any{"mathml": head + `<mi>B</mi><mo>∉</mo>` + squareOfA + `</math>`}},
		FormerKey: map[string]any{"m": head + `<mi>B</mi>` + formerNotin + squareOfA + `</math>`},
	}
	formers := FormerFormulas(document)
	former, was, _ := FormerOf(document, "m")
	drafts := []MeaningDraft{{Formula: was, Node: "4", Args: []string{"0"}, Status: MeaningConfirmed}, {Formula: was, Node: "2"}, {Formula: strings.Repeat("0", 64), Node: "4"}}
	carried := CarryMeanings(formers, drafts)
	if carried[0].Formula != former.Hash || carried[0].Node != "2" || carried[1].Formula != was || carried[2].Formula != drafts[2].Formula {
		t.Errorf("carried %+v", carried)
	}
	if own := CarryMeanings(formers, append(drafts, MeaningDraft{Formula: former.Hash, Node: "2"})); own[0].Formula != was {
		t.Errorf("an entry replaced the part's own: %+v", own[0])
	}
}
