package mathml

import "testing"

// A tag typesetting math (\tag{by $x^2$}) keeps its formula in the label cell; the label's text is
// its text runs and the formula's glyphs, the edge no-break space reading as a space. Other math
// in a label cell (luamml's own tags) is not read, as before.
func TestLabelTextReadsTagFormulas(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>(by` + "\u00a0" +
		`</mtext><mrow class="tag-formula"><msup><mi>𝑥</mi><mn>2</mn></msup></mrow><mtext>)</mtext></mtd>` +
		`<mtd><mi>a</mi></mtd></mtr><mtr><mtd intent=":equation-label"><mtext>(1</mtext><mo>′</mo><mtext>)</mtext></mtd>` +
		`<mtd><mi>b</mi></mtd></mtr></mtable></math>`)
	if got := LabelText(root.Row(1).Elements()[0]); got != "(by 𝑥2)" {
		t.Errorf("label text %q, want (by 𝑥2)", got)
	}
	if got := LabelText(root.Row(2).Elements()[0]); got != "(1)" {
		t.Errorf("label text %q, want (1)", got)
	}
}

// The spliced math of a merged tag is direct cell math, not read in the label text (like
// luamml's own tags): the label text is the cell's mtext alone, as the document validation
// reads it (lib/relatex/document.rb label_text).
func TestLabelTextOfSplicedTagMath(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr><mtd intent=":equation-label">` +
		`<mtext>(for </mtext><mi>r</mi><mo>=</mo><mtext>)</mtext></mtd>` +
		`<mtd><mi>a</mi></mtd></mtr></mtable></math>`)
	if got := LabelText(root.Row(1).Elements()[0]); got != "(for )" {
		t.Errorf("label text %q, want (for )", got)
	}
}

// A tag typesetting words and math (\tag{for $r = \frac{1}{2}$}) whose row TeX set as one formula
// keeps its math in the label cell: splicing the tag formula's children into the cell, as
// printed. A tag of math alone, or of math joined by punctuation, keeps its tag formula (a
// formula of its own).
func TestMergeMixedTagFormulas(t *testing.T) {
	const head = `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable class="align"><mtr><mtd intent=":equation-label">`
	const tail = `</mtd><mtd><mi>x</mi></mtd></mtr></mtable></math>`
	cases := map[string]struct{ cell, want string }{
		"words and math": {
			`<mtext>(for </mtext><mrow class="tag-formula"><mi>r</mi><mo>=</mo><mfrac><mn>1</mn><mn>2</mn></mfrac></mrow><mtext>) </mtext>`,
			`<mtext>(for </mtext><mi>r</mi><mo>=</mo><mfrac><mn>1</mn><mn>2</mn></mfrac><mtext>) </mtext>`,
		},
		"math alone": {
			`<mtext>(</mtext><mrow class="tag-formula"><msup><mi>A</mi><mo>′</mo></msup></mrow><mtext>)</mtext>`,
			`<mtext>(</mtext><mrow class="tag-formula"><msup><mi>A</mi><mo>′</mo></msup></mrow><mtext>)</mtext>`,
		},
		"math joined by punctuation": {
			`<mtext>(</mtext><mrow class="tag-formula"><mi>R</mi></mrow><mtext>-</mtext><mrow class="tag-formula"><mi>S</mi></mrow><mtext>)</mtext>`,
			`<mtext>(</mtext><mrow class="tag-formula"><mi>R</mi></mrow><mtext>-</mtext><mrow class="tag-formula"><mi>S</mi></mrow><mtext>)</mtext>`,
		},
	}
	for name, test := range cases {
		source := head + test.cell + tail
		if got := MergeMixedTagFormulas(source); got != head+test.want+tail {
			t.Errorf("%s: got %s, want %s", name, got, head+test.want+tail)
		}
		if mixed := HasMixedTagLabel(source); mixed != (test.want != test.cell) {
			t.Errorf("%s: HasMixedTagLabel %v", name, mixed)
		}
	}
	if got := MergeMixedTagFormulas(`<math><mi>x</mi></math>`); got != `<math><mi>x</mi></math>` {
		t.Errorf("unparseable source changed: %s", got)
	}
}
