package mathml

import "testing"

func TestTheArrowUnderALimitIsOne(t *testing.T) {
	box := func(tail string) string {
		return `<mpadded depth="3.9pt" height="6.9pt" width="13.8pt"><mrow><mpadded depth="0pt" height="0pt" lspace="0pt" voffset="0pt" width="0pt"><mrow>` + limitLetters +
			`</mrow></mpadded><mpadded depth="0pt" height="0pt" lspace="0pt" voffset="-4.9pt" width="0pt"><mrow>` + tail + `</mrow></mpadded></mrow></mpadded>`
	}
	right := box(`<mo lspace="0" rspace="0">−</mo><mspace width="-0.389em"/><mo lspace="0" rspace="0" stretchy="false">→</mo>`)
	left := box(`<mo lspace="0" rspace="0" stretchy="false">←</mo><mspace width="-0.389em"/><mpadded depth="0pt" height="0pt" width="7pt"><mrow><mo>−</mo></mrow></mpadded>`)
	limit := func(arrow string) string {
		return `<munder><mrow>` + limitLetters + `</mrow><mo lspace="0" rspace="0" stretchy="true">` + arrow + `</mo></munder>`
	}
	index := `<munder><mi>n</mi><mo>_</mo></munder>`
	other := box(`<mo>→</mo>`)
	for source, want := range map[string]string{
		`<math>` + left + `<mi>x</mi></math>`:                                   `<math>` + limit("←") + `<mi>x</mi></math>`,
		`<math><munder>` + right + index + `</munder><mi>x</mi></math>`:         `<math><msub><mpadded depth="3.9pt">` + limit("→") + `</mpadded>` + index + `</msub><mi>x</mi></math>`,
		`<math display="block"><munder>` + right + `<mi>n</mi></munder></math>`: `<math display="block"><munder>` + limit("→") + `<mi>n</mi></munder></math>`,
		`<math>` + right + left + `</math>`:                                     `<math>` + limit("→") + limit("←") + `</math>`,
		`<math>` + other + `<mo>−</mo></math>`:                                  `<math>` + other + `<mo>−</mo></math>`,
	} {
		if got := JoinLimitArrows(source); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}
