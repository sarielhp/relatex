package mathml

import "testing"

// An amsmath equation's leading empty group ({}{}u=v) collects as an empty mrow before the
// formula; it carries nothing and is dropped. books/0003 Definition 1.1.5's
// {\mathrm{N}}_{\le r}{}{\left(\mathrm{p}\right)} has one after its subscript, between the
// subscripted N and the fence.
func TestDropEmptyRowsRemovesEmptyGroups(t *testing.T) {
	const head = `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML">`
	cases := map[string]struct{ source, want string }{
		"amsmath leading row": {
			head + `<mrow/><mi>𝑢</mi><mo lspace="0.278em" rspace="0.278em">=</mo><mi>𝑣</mi></math>`,
			head + `<mi>𝑢</mi><mo lspace="0.278em" rspace="0.278em">=</mo><mi>𝑣</mi></math>`,
		},
		"book-0003 definition row": {
			head + `<mrow><mrow><msub><mi mathvariant="normal">N</mi><mrow><mo>≤</mo><mi>𝑟</mi></mrow></msub></mrow>` +
				`<mrow/><mrow><mo fence="true" lspace="0" rspace="0" symmetric="true">(</mo><mi>𝑝</mi>` +
				`<mo fence="true" lspace="0" rspace="0" symmetric="true">)</mo></mrow></mrow></math>`,
			head + `<mrow><mrow><msub><mi mathvariant="normal">N</mi><mrow><mo>≤</mo><mi>𝑟</mi></mrow></msub></mrow>` +
				`<mrow><mo fence="true" lspace="0" rspace="0" symmetric="true">(</mo><mi>𝑝</mi>` +
				`<mo fence="true" lspace="0" rspace="0" symmetric="true">)</mo></mrow></mrow></math>`,
		},
		"paired empty row": {
			`<math><mrow><mrow></mrow><mi>x</mi></mrow></math>`,
			`<math><mrow><mi>x</mi></mrow></math>`,
		},
		"nested empty rows collapse": {
			`<math><mrow><mrow><mrow/></mrow><mi>x</mi></mrow></math>`,
			`<math><mrow><mi>x</mi></mrow></math>`,
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			got := DropEmptyRows(test.source)
			if got != test.want {
				t.Fatalf("DropEmptyRows(%s)\n got %s\nwant %s", test.source, got, test.want)
			}
		})
	}
}

// A mrow with an attribute stays for links, browser checks and speech; a positional mrow
// argument (a script base or index) stays because removing it would change the arity.
func TestDropEmptyRowsKeepsAttributesAndPositionalRows(t *testing.T) {
	cases := map[string]string{
		"id":                `<math><mrow id="m1"/><mi>x</mi></math>`,
		"intent":            `<math><mrow intent="absolute-value"/><mi>x</mi></math>`,
		"class":             `<math><mrow class="tag-formula"/><mi>x</mi></math>`,
		"script base":       `<math><msup><mrow/><mn>14</mn></msup><mi>C</mi></math>`,
		"subscript index":   `<math><msubsup><mi>F</mi><mrow/><mi>𝖳</mi></msubsup></math>`,
		"fraction":          `<math><mfrac><mrow/><mi>x</mi></mfrac></math>`,
		"whitespace row":    `<math><mrow> </mrow><mi>x</mi></math>`,
		"not mathml markup": `<mi>x</mi>`,
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			if got := DropEmptyRows(source); got != source {
				t.Fatalf("DropEmptyRows(%s) = %s, want unchanged", source, got)
			}
		})
	}
	if got, want := DropEmptyRows(`<math><mrow id="row"><mrow/></mrow></math>`), `<math><mrow id="row"></mrow></math>`; got != want {
		t.Fatalf("attributed row kept with empty child removed: got %s, want %s", got, want)
	}
}
