package typstmath

import (
	"slices"
	"testing"
)

// The tag (for r = a/b) of books/0004 is words and a formula; a number and a tag of letters alone are their text.
func TestLabelForms(t *testing.T) {
	const open, label = `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable>`, `<mtd intent=":equation-label">`
	formula := `<mrow class="tag-formula"><mi>𝑟</mi><mo>=</mo><mfrac><mi>𝑎</mi><mi>𝑏</mi></mfrac></mrow>`
	got := (&MathWriter{}).LabelForms(open +
		`<mtr>` + label + `<mtext>(for </mtext>` + formula + `<mtext>)</mtext></mtd><mtd><mi>x</mi></mtd></mtr>` +
		`<mtr>` + label + `<mtext>(1)</mtext></mtd><mtd><mi>y</mi></mtd></mtr>` +
		`<mtr>` + label + `<mtext>(for </mtext><mi>𝑟</mi><mo>=</mo><mi>𝑎</mi><mtext>)</mtext></mtd><mtd><mi>w</mi></mtd></mtr>` + // merged
		`<mtr>` + label + `<mtext>(</mtext><mi>A</mi><mtext>)</mtext></mtd><mtd><mi>v</mi></mtd></mtr>` +
		`<mtr><mtd><mi>z</mi></mtd></mtr></mtable></math>`)
	if want := []string{`(for $inline(r = frac(a, b))$)`, "", `(for $r = a$)`, "", ""}; !slices.Equal(got, want) {
		t.Errorf("forms %q, want %q", got, want)
	}
	if got := (&MathWriter{}).LabelForms(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`); got != nil {
		t.Errorf("a formula without rows has forms %q", got)
	}
}
