package mathml

import "testing"

// braceFillCellText is one flattened leader piece cell as DropBraceFill recognises it:
// an absolutely placed cell (lspace, voffset) holding a fixed-size piece (height, width)
// whose glyph is the soft hyphen LuaMML writes for stix's \braceex slot.
func braceFillCellText(lspace, voffset, height, width string) string {
	return `<mpadded depth="0pt" height="0pt" lspace="` + lspace + `pt" voffset="` + voffset + `pt" width="0pt">` +
		`<mpadded depth="0.000000pt" height="` + height + `pt" width="` + width + `pt">` +
		`<mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt">` +
		`<mrow><mi>` + "\u00ad" + `</mi></mrow></mpadded></mpadded></mpadded>`
}

func TestDropBraceFill(t *testing.T) {
	const height, width = "1.344947", "2.241594"
	cell := func(lspace string) string { return braceFillCellText(lspace, "-6.655021", height, width) }
	underBrace := `<mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="-6.655021pt" width="0pt">` +
		`<mrow><mo lspace="0" rspace="0" stretchy="true">⏟</mo></mrow></mpadded>`
	overBrace := `<mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="5.310059pt" width="0pt">` +
		`<mrow><mo stretchy="true">⏞</mo></mrow></mpadded>`
	overCell := func(lspace string) string { return braceFillCellText(lspace, "5.310059", height, width) }
	space := `<mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="-6.655021pt" width="0pt">` +
		`<mspace depth="0.000000pt" height="0.000000pt" width="7.238025pt"/></mpadded>`

	for name, test := range map[string]struct{ source, want string }{
		"underbrace fill run": {
			source: `<math><munder><mrow>` + underBrace + cell("7.238025") + cell("9.479619") + cell("11.721213") + `</mrow></munder></math>`,
			want:   `<math><munder><mrow>` + underBrace + `</mrow></munder></math>`,
		},
		"overbrace fill run": {
			source: `<math><mover><mrow>` + overBrace + overCell("7.655496") + overCell("9.897090") + `</mrow></mover></math>`,
			want:   `<math><mover><mrow>` + overBrace + `</mrow></mover></math>`,
		},
		"flattened duplicate run": {
			source: `<math><mrow>` + space + cell("7.238025") + cell("9.479619") + `</mrow></math>`,
			want:   `<math><mrow>` + space + `</mrow></math>`,
		},
		"lone piece after the brace": {
			source: `<math><munder><mrow>` + underBrace + cell("7.238025") + `</mrow></munder></math>`,
			want:   `<math><munder><mrow>` + underBrace + `</mrow></munder></math>`,
		},
		"lone soft hyphen kept": {
			source: `<math><mrow>` + space + cell("7.238025") + `</mrow></math>`,
			want:   `<math><mrow>` + space + cell("7.238025") + `</mrow></math>`,
		},
		"different baseline kept": {
			source: `<math><mrow>` + cell("7.238025") + braceFillCellText("9.479619", "-7.551637", height, width) + `</mrow></math>`,
			want:   `<math><mrow>` + cell("7.238025") + braceFillCellText("9.479619", "-7.551637", height, width) + `</mrow></math>`,
		},
		"not stepped kept": {
			source: `<math><mrow>` + cell("7.238025") + cell("7.238025") + `</mrow></math>`,
			want:   `<math><mrow>` + cell("7.238025") + cell("7.238025") + `</mrow></math>`,
		},
		"plain soft hyphens kept": {
			source: `<math><mrow><mi>` + "\u00ad" + `</mi><mi>` + "\u00ad" + `</mi></mrow></math>`,
			want:   `<math><mrow><mi>` + "\u00ad" + `</mi><mi>` + "\u00ad" + `</mi></mrow></math>`,
		},
		"no soft hyphen": {
			source: `<math><mi>x</mi></math>`,
			want:   `<math><mi>x</mi></math>`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := DropBraceFill(test.source); got != test.want {
				t.Fatalf("DropBraceFill() = %s, want %s", got, test.want)
			}
		})
	}
}
