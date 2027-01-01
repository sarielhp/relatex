package typstmath

import (
	"os"
	"strings"
	"testing"
)

func TestDrawnSigns(t *testing.T) {
	for formula, want := range map[string]string{
		`<mo data-relatex-length="29.888pt" stretchy="true">→</mo>`: "stretch(->, size: #29.888pt)",
		`<mo data-relatex-height="1.800" fence="true">↓</mo>`:       "stretch(arrow.b, size: #1.8em)",
		`<mo data-relatex-height="1.000" fence="true">↓</mo>`:       "arrow.b",
		`<mo>−</mo><mspace width="-0.167em"/><mo>→</mo>`:            "⟶",
		`<mo stretchy="false">→</mo>`:                               "->",
	} {
		if got := new(MathWriter).Convert("<math>" + formula + "</math>"); got != want {
			t.Errorf("%s\n got %s\nwant %s", formula, got, want)
		}
	}
}

// A small diagram of amscd is one of three columns, though they touch: it was run together in one line.
func TestDiagramHasColumns(t *testing.T) {
	formula, err := os.ReadFile("testdata/diagram.xml")
	if err != nil {
		t.Fatal(err)
	}
	const want = `mat(delim: #none, S, thick limits(stretch(->, size: #29.888pt))^j, T; ` +
		`stretch(arrow.b, size: #1.8em), "", stretch(arrow.b, size: #1.8em) script(p); U, stretch(=, size: #29.888pt), V)`
	if got := strings.TrimSpace(new(MathWriter).Convert(string(formula))); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}

// The signs of \big and its kin have a strut beside them; Typst set them as small as a letter (books/0002).
func TestSignsOfBig(t *testing.T) {
	for sign, want := range map[string]string{
		"(": `stretch(\(, size: #1.8em)`, "}": `stretch(\}, size: #1.8em)`, "⟩": "stretch(chevron.r, size: #1.8em)",
		"|": `class("normal", stretch(|, size: #1.8em))`, "/": `stretch(\/, size: #1.8em)`,
	} {
		strut := `<mspace depth="0pt" height="17.9pt" width="0.000000pt"/><mspace width="0.000pt"/>`
		formula := `<math><mrow><mo data-relatex-height="1.800" fence="true">` + sign + `</mo>` + strut + `</mrow></math>`
		if got := new(MathWriter).Convert(formula); got != want {
			t.Errorf("%s: got %s, want %s", sign, got, want)
		}
	}
	if !oneToken(`stretch(\(, size: #1.2em)`) || oneToken(`\( a`) {
		t.Error("a bracket in stretch() is one sign")
	}
}
