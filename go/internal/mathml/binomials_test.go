package mathml

import (
	"strings"
	"testing"
)

func TestTheDelimitersOfABinomialHaveTheSizeOfTheirStyle(t *testing.T) {
	const (
		sum   = `<mfrac linethickness="0.000000pt"><mi>𝑛</mi><mn>2</mn></mfrac>`
		plain = `<mo lspace="0" rspace="0">(</mo>` + sum + `<mo lspace="0" rspace="0">)</mo>`
	)
	sized := func(height string) string {
		return strings.ReplaceAll(plain, "<mo ", `<mo data-relatex-height="`+height+`" `)
	}
	for source, want := range map[string]string{
		`<math>` + plain + `</math>`:                                                                               `<math>` + sized("1.200") + `</math>`,
		`<math display="block">` + plain + `</math>`:                                                               `<math display="block">` + sized("2.400") + `</math>`,
		`<math display="block"><mtable><mtr><mtd>` + plain + `</mtd></mtr></mtable></math>`:                        `<math display="block"><mtable><mtr><mtd>` + sized("1.200") + `</mtd></mtr></mtable></math>`,
		`<math display="block"><mfrac><mn>1</mn><mrow>` + plain + `</mrow></mfrac></math>`:                         `<math display="block"><mfrac><mn>1</mn><mrow>` + sized("1.200") + `</mrow></mfrac></math>`,
		`<math display="block"><msup><mi>𝑥</mi><mrow>` + plain + `</mrow></msup></math>`:                           `<math display="block"><msup><mi>𝑥</mi><mrow>` + sized("1.429") + `</mrow></msup></math>`,
		`<math><mstyle displaystyle="true" scriptlevel="0">` + plain + `</mstyle></math>`:                          `<math><mstyle displaystyle="true" scriptlevel="0">` + sized("2.400") + `</mstyle></math>`,
		`<math><mfrac><mn>1</mn><msup><mi>𝑥</mi><mrow>` + plain + `</mrow></msup></mfrac></math>`:                  `<math><mfrac><mn>1</mn><msup><mi>𝑥</mi><mrow>` + sized("2.000") + `</mrow></msup></mfrac></math>`,
		`<math><mo fence="true" symmetric="true">(</mo>` + sum + `<mo fence="true" symmetric="true">)</mo></math>`: `<math><mo fence="true" symmetric="true">(</mo>` + sum + `<mo fence="true" symmetric="true">)</mo></math>`,
		`<math><mo stretchy="false">(</mo>` + sum + `<mo stretchy="false">)</mo></math>`:                           `<math><mo stretchy="false">(</mo>` + sum + `<mo stretchy="false">)</mo></math>`,
		`<math><mo lspace="0">(</mo><mfrac><mn>1</mn><mn>2</mn></mfrac><mo lspace="0">)</mo></math>`:               `<math><mo lspace="0">(</mo><mfrac><mn>1</mn><mn>2</mn></mfrac><mo lspace="0">)</mo></math>`,
	} {
		if got := Rewrite(source); got != want || Rewrite(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}
