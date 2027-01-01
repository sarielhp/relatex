package mathml

import "testing"

func TestTheSignOfATableHasNoBoxAndNoSpaceOfItsOwn(t *testing.T) {
	const (
		box   = `<mpadded depth="0.000000pt" height="8.233307pt" voffset="1.116653pt" width="9.333359pt"><mo stretchy="false">≅</mo></mpadded>`
		space = `<mspace width="0.278em"/>`
		slash = `<mo lspace="0.278em" rspace="0">` + solidus + `</mo>`
	)
	for source, want := range map[string]string{
		`<math><mi>𝐺</mi>` + space + box + space + `<mi>𝐾</mi></math>`:                              `<math><mi>𝐺</mi><mo lspace="0.278em" rspace="0.278em" stretchy="false">≅</mo><mi>𝐾</mi></math>`,
		`<math><mi>𝐺</mi>` + slash + box + space + `<mi>𝐾</mi></math>`:                              `<math><mi>𝐺</mi><mo lspace="0.278em" rspace="0.278em" stretchy="false">≇</mo><mi>𝐾</mi></math>`,
		`<math><mi>𝐺</mi>` + space + `<msub>` + box + `<mi>𝑥</mi></msub>` + space + `</math>`:       `<math><mi>𝐺</mi>` + space + `<msub><mo lspace="0" rspace="0" stretchy="false">≅</mo><mi>𝑥</mi></msub>` + space + `</math>`,
		`<math><mi>𝐺</mi>` + slash + `<msub>` + box + `<mi>𝑥</mi></msub>` + space + `</math>`:       `<math><mi>𝐺</mi><msub><mo rspace="0" lspace="0.278em" stretchy="false">≇</mo><mi>𝑥</mi></msub>` + space + `</math>`,
		`<math><mi>𝑎</mi><mo stretchy="false">≐</mo><mi>𝑏</mi></math>`:                              `<math><mi>𝑎</mi><mo lspace="0" rspace="0" stretchy="false">≐</mo><mi>𝑏</mi></math>`,
		`<math><mpadded voffset="2.000000pt" width="9pt"><mrow><mo>≅</mo></mrow></mpadded></math>`:  `<math><mpadded voffset="2.000000pt" width="9pt"><mrow><mo lspace="0" rspace="0">≅</mo></mrow></mpadded></math>`,
		`<math><mi>𝑋</mi>` + space + `<mrow><mo stretchy="false">⇢</mo></mrow>` + space + `</math>`: `<math><mi>𝑋</mi>` + space + `<mrow><mo lspace="0" rspace="0" stretchy="false">⇢</mo></mrow>` + space + `</math>`,
	} {
		if got := Rewrite(source); got != want || Rewrite(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}
