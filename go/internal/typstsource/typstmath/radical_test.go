package typstmath

import "testing"

// A radical sign standing alone (a check mark in a table cell, papers6/0641, 0238, 1281) is the character:
// Typst reads a bare √ as the root function and fails on "expected expression".
func TestLoneRadicalSignIsQuoted(t *testing.T) {
	cases := map[string]string{
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>√</mi></math>`:                `"√"`,
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>√</mo></math>`:                `"√"`,
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><msqrt><mi>x</mi></msqrt></math>`: `sqrt(x)`,
	}
	for mathml, want := range cases {
		if got := (&MathWriter{}).Convert(mathml); got != want {
			t.Errorf("convert(%s) = %q, want %q", mathml, got, want)
		}
	}
}

// \pmb overstrikes its glyph in three pulled-back copies (LuaMML's mspaces and
// mpaddeds, papers6/0519): one bold copy prints what \pmb means, where the copies
// side by side read as the symbol thrice. Identical cores only: two different glyphs
// pulled together are not an overstrike.
func TestPoorMansBoldCollapsesToOneBoldCopy(t *testing.T) {
	vee := `<mrow><mspace width="-0.044em"/><mpadded depth="0.000000pt" height="5.534817pt" width="6.641780pt"><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow><mstyle displaystyle="true" scriptlevel="0"><mi>∨</mi></mstyle></mrow></mpadded></mpadded><mspace width="-6.642pt"/><mspace width="0.022em"/><mpadded depth="0.000000pt" height="5.811550pt" voffset="0.276733pt" width="6.641780pt"><mpadded depth="0.000000pt" height="5.534817pt" width="6.641780pt"><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow><mstyle displaystyle="true" scriptlevel="0"><mi>∨</mi></mstyle></mrow></mpadded></mpadded></mpadded><mspace width="-6.642pt"/><mspace width="0.022em"/><mpadded depth="0.000000pt" height="5.534817pt" width="6.641780pt"><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow><mstyle displaystyle="true" scriptlevel="0"><mi>∨</mi></mstyle></mrow></mpadded></mpadded></mrow>`
	cases := map[string]string{
		`<math xmlns="http://www.w3.org/1998/Math/MathML">` + vee + `</math>`: `bold(or)`,
		// A negative thin space between equal symbols is spacing (\int\!\int), not \pmb.
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo>∫</mo><mspace width="-0.167em"/><mo>∫</mo></mrow></math>`: `integral #h(-0.167em) integral`,
		// Two different glyphs pulled back over each other are no overstrike.
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mspace width="-0.044em"/><mpadded width="6.641780pt"><mrow><mi>∨</mi></mrow></mpadded><mspace width="-6.642pt"/><mspace width="0.022em"/><mpadded width="6.641780pt"><mrow><mi>∧</mi></mrow></mpadded></mrow></math>`: `or and`,
	}
	for mathml, want := range cases {
		if got := (&MathWriter{}).Convert(mathml); got != want {
			t.Errorf("convert(%s) = %q, want %q", mathml, got, want)
		}
	}
}

// A drawn rule over a blank base takes the base's width (papers6/0519's
// \pmb{\overline{\parbox{7pt}{}}}): overline("") drew no bar at all.
func TestBlankBaseDrawnAccentKeepsItsWidth(t *testing.T) {
	mover := `<mover><mpadded depth="0.797014pt" height="5.778334pt" width="6.973848pt"><mrow><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="5.778334pt" width="0pt"><mspace depth="0.000000pt" height="0.000000pt" width="0.000000pt"/></mpadded></mrow></mpadded><mo>‾</mo></mover>`
	cases := map[string]string{
		`<math xmlns="http://www.w3.org/1998/Math/MathML">` + mover + `</math>`: `overline(#box(width: 6.974pt, height: 5.778pt))`,
		// The \pmb group around it collapses to the one bold rule.
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mspace width="-0.044em"/><mpadded depth="0.797014pt" height="7.770756pt" width="6.973848pt"><mrow><mstyle displaystyle="true" scriptlevel="0">` + mover + `</mstyle></mrow></mpadded><mspace width="-6.974pt"/><mspace width="0.022em"/><mpadded depth="0.520281pt" height="8.047489pt" voffset="0.276733pt" width="6.973848pt"><mpadded depth="0.797014pt" height="7.770756pt" width="6.973848pt"><mrow><mstyle displaystyle="true" scriptlevel="0">` + mover + `</mstyle></mrow></mpadded></mpadded><mspace width="-6.974pt"/><mspace width="0.022em"/><mpadded depth="0.797014pt" height="7.770756pt" width="6.973848pt"><mrow><mstyle displaystyle="true" scriptlevel="0">` + mover + `</mstyle></mrow></mpadded></mrow></math>`: `bold(overline(#box(width: 6.974pt, height: 5.778pt)))`,
	}
	for mathml, want := range cases {
		if got := (&MathWriter{}).Convert(mathml); got != want {
			t.Errorf("convert(%s) = %q, want %q", mathml, got, want)
		}
	}
}
