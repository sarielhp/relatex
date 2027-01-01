package typstmath

import "testing"

// An alignment by itself is the rows of its equation; one beside something else keeps its rows to itself, without the
// empty one of a \\ behind the last.
func TestAlignmentBesideSomething(t *testing.T) {
	const table = `<mtable columnalign="right left"><mtr><mtd><mi>a</mi></mtd><mtd><mo>=</mo><mi>b</mi></mtd></mtr>` +
		`<mtr><mtd><mi>c</mi></mtd><mtd><mo>=</mo><mi>d</mi></mtd></mtr><mtr><mtd/><mtd/></mtr></mtable>`
	const matrix = "mat(delim: #none, row-gap: #0.65em, a & = b; c & = d)"
	for mathml, want := range map[string]string{
		`<math><mi>x</mi><mo>=</mo>` + table + `</math>`:                "x = " + matrix,
		`<math>` + table + `<mspace width="20pt"/>` + table + `</math>`: matrix + " #h(20pt) " + matrix,
		`<math><mspace width="0pt"/>` + table + `</math>`:               "a & = b \\\n  c & = d \\\n   & ",
	} {
		if got := (&MathWriter{}).Convert(mathml); got != want {
			t.Errorf("%s:\n got %q\nwant %q", mathml, got, want)
		}
	}
}
