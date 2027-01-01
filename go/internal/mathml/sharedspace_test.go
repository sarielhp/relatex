package mathml

import "testing"

func TestASpaceIsStatedOnce(t *testing.T) {
	const (
		bracket = `<mo lspace="0" rspace="0.278em" stretchy="false">)</mo>`
		sum     = `<munder><mo lspace="0.278em" movablelimits="true" rspace="0">⨁</mo><mi>𝑛</mi></munder>`
	)
	for source, want := range map[string]string{
		`<math>` + bracket + `<mo stretchy="false">≅</mo>` + sum + `</math>`:                                                               `<math>` + bracket + `<mo lspace="0" rspace="0" stretchy="false">≅</mo>` + sum + `</math>`,
		`<math>` + bracket + `<mo rspace="0.278em" stretchy="false">≅</mo><mi>𝐻</mi></math>`:                                               `<math>` + bracket + `<mo lspace="0" rspace="0.278em" stretchy="false">≅</mo><mi>𝐻</mi></math>`,
		`<math><mi>𝐻</mi><mo stretchy="false">≅</mo><mi>𝐺</mi></math>`:                                                                     `<math><mi>𝐻</mi><mo lspace="0" rspace="0" stretchy="false">≅</mo><mi>𝐺</mi></math>`,
		`<math><mo lspace="0" rspace="0" stretchy="false">)</mo><mo stretchy="false">≅</mo><mi>𝐺</mi></math>`:                              `<math><mo lspace="0" rspace="0" stretchy="false">)</mo><mo lspace="0" rspace="0" stretchy="false">≅</mo><mi>𝐺</mi></math>`,
		`<math><msub>` + bracket + `<mi>𝑈</mi></msub><mo rspace="0.278em" stretchy="false">≅</mo><mi>𝐻</mi></math>`:                        `<math><msub><mo lspace="0" rspace="0" stretchy="false">)</mo><mi>𝑈</mi></msub><mo lspace="0.278em" rspace="0.278em" stretchy="false">≅</mo><mi>𝐻</mi></math>`,
		`<math><mi>𝐻</mi><mo lspace="0.278em" stretchy="false">≅</mo><mrow><mo lspace="0.278em" rspace="0">(</mo><mi>𝐺</mi></mrow></math>`: `<math><mi>𝐻</mi><mo rspace="0" lspace="0.278em" stretchy="false">≅</mo><mrow><mo lspace="0.278em" rspace="0">(</mo><mi>𝐺</mi></mrow></math>`,
	} {
		if got := Rewrite(source); got != want || Rewrite(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}
