package mathml

import "testing"

func TestSpaceBeforeAccents(t *testing.T) {
	const (
		one    = `<mrow><mover><mrow><mspace depth="0pt" height="6.8pt" width="7.790pt"/><mspace width="1.660pt"/></mrow><mo>˜</mo></mover><mspace width="-1.660pt"/><mspace width="-7.790pt"/></mrow>`
		two    = `<mrow><mover><mstyle displaystyle="false" scriptlevel="0"><mover><mspace width="5.7pt"/><mo>¯</mo></mover></mstyle><mo>¯</mo></mover><mspace width="-5.7pt"/></mrow>`
		space  = `<mspace width="0.278em"/>`
		letter = `<mi>𝐹</mi>`
		before = `<math><mo lspace="0.278em" rspace="0">=</mo>`
	)
	for source, want := range map[string]string{
		before + one + space + letter + `</math>`:                                         before + space + one + letter + `</math>`,
		before + two + space + letter + `</math>`:                                         before + space + two + letter + `</math>`,
		`<math><mfrac><mrow>` + one + space + letter + `</mrow><mn>2</mn></mfrac></math>`: `<math><mfrac><mrow>` + space + one + letter + `</mrow><mn>2</mn></mfrac></math>`,
	} {
		if got := Rewrite(source); got != want || Rewrite(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	for _, kept := range []string{
		before + one + letter + `</math>`,
		before + one + `<mspace width="1.000em"/>` + letter + `</math>`,
		`<math><mrow><mover><mi>𝑥</mi><mo>¯</mo></mover><mspace width="-5.7pt"/></mrow>` + space + letter + `</math>`,
	} {
		if got := Rewrite(kept); got != kept {
			t.Errorf("changed to %s", got)
		}
	}
}

// Two accents set in a \mathchoice arrive without a row of their own (decision 220).
func TestLooseAccentsAreGrouped(t *testing.T) {
	const (
		accents = `<mover><mstyle displaystyle="false" scriptlevel="0"><mover><mspace width="5.7pt"/><mo>¯</mo></mover></mstyle><mo>˙</mo></mover><mspace width="-5.7pt"/>`
		letter  = `<msup><mi>𝑇</mi><mn>2</mn></msup>`
	)
	for source, want := range map[string]string{
		`<math>` + accents + letter + `</math>`:                   `<math><mrow>` + accents + `</mrow>` + letter + `</math>`,
		`<math><mrow>` + accents + `</mrow></math>`:               `<math><mrow>` + accents + `</mrow></math>`,
		`<math><mrow>` + accents + `</mrow>` + letter + `</math>`: `<math><mrow>` + accents + `</mrow>` + letter + `</math>`,
	} {
		if got := Rewrite(source); got != want || Rewrite(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}
