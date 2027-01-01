package typstmath

import "testing"

func TestIntegralsPulledTogether(t *testing.T) {
	const sign = `<mo lspace="0" rspace="0">∫</mo>`
	const back = `<mspace width="-0.333em"/><mspace width="-0.167em"/>`
	const lead = `<mspace width="0.389em"/><mspace width="0.111em"/>`
	for formula, want := range map[string]string{
		"<mrow>" + lead + sign + back + sign + "</mrow><mi>𝑓</mi>":                                 "integral #h(-0.5em) integral f",
		"<mrow>" + lead + sign + back + sign + back + sign + "</mrow>":                             "integral #h(-0.5em) integral #h(-0.5em) integral",
		`<mrow><mspace width="0.389em"/>` + sign + `<mspace width="-0.333em"/>` + sign + "</mrow>": "integral #h(-0.333em) integral",
		sign + `<mspace width="-0.333em"/><msub>` + sign + "<mi>𝐴</mi></msub>":                     "integral #h(-0.333em) integral_A",
		sign + sign: "integral integral",
		sign + `<mspace width="0.167em"/>` + sign: "integral thin integral",
		"<mrow>" + lead + sign + "</mrow>":        "#h(5pt) integral",
	} {
		if got := new(MathWriter).Convert("<math>" + formula + "</math>"); got != want {
			t.Errorf("%s\n got %s\nwant %s", formula, got, want)
		}
	}
}
