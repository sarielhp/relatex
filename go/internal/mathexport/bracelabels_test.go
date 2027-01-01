// suite: unit
package mathexport

import "testing"

// Heard before: "quantity quantity a plus b with bottom brace below with noise below".
func TestALabelledBraceHasAnEnd(t *testing.T) {
	const (
		sum   = `<mrow><mi>a</mi><mo>+</mo><mi>b</mi></mrow>`
		under = `<munder accentunder="true">` + sum + `<mo stretchy="true">⏟</mo></munder>`
		over  = `<mover accent="true">` + sum + `<mo stretchy="true">⏞</mo></mover>`
		label = `<mtext>noise</mtext>`
		below = "_(_quantity,$body,_end,_quantity,_with,_brace,_below,_labelled,$low,_end,_label)"
		above = "_(_quantity,$body,_end,_quantity,_with,_brace,_above,_labelled,$high,_end,_label)"
	)
	for body, want := range map[string]string{
		`<munder>` + under + label + `</munder>`: below,
		`<mover><mover accent="true"><mspace width="9pt"/><mo stretchy="true">⏞</mo></mover>` + label + `</mover>`: "_(_brace,_above,_labelled,$high,_end,_label)",
		`<mover>` + over + label + `</mover>`:         above,
		`<munder>` + over + label + `</munder>`:       "",
		under:                                         "",
		`<munder>` + under + `<mrow></mrow></munder>`: "",
		`<munder><munder>` + sum + `<mo>_</mo></munder>` + label + `</munder>`:                   "",
		`<munder><mo>lim</mo><mi>n</mi></munder>`:                                                "",
		`<munder>` + `<mrow><munder>` + sum + `<mo>⏟</mo></munder></mrow>` + label + `</munder>`: "",
	} {
		if got := namesIn(body); got != want {
			t.Errorf("%s: %q, want %q", body, got, want)
		}
	}
}
