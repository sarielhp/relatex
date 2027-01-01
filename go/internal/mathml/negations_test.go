package mathml

import (
	"strings"
	"testing"
)

const struckIn = `<mpadded depth="0.389515pt" height="7.471980pt" width="6.641780pt"><mrow>` +
	`<mpadded depth="0pt" height="0pt" lspace="1.106963pt" voffset="0.000000pt" width="0pt"><mrow><mspace width="0.056em"/><mo lspace="0" rspace="0">/</mo></mrow></mpadded>` +
	`<mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mpadded depth="0.389515pt" height="5.370835pt" width="6.641780pt">` +
	`<mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow><mo lspace="0" rspace="0">∈</mo></mrow></mpadded></mpadded></mpadded></mrow></mpadded>`

func TestCollapseNegations(t *testing.T) {
	const space = `<mspace width="0.278em"/>`
	slash := func(relation string) string {
		return `<mo lspace="0.278em" rspace="0">` + solidus + `</mo><mo lspace="0" rspace="0.278em">` + relation + `</mo>`
	}
	for name, test := range map[string]struct{ source, want string }{
		"notin":             {space + struckIn + space, `<mo lspace="0.278em" rspace="0.278em">∉</mo>`},
		"notin in a script": {struckIn, `<mo lspace="0" rspace="0">∉</mo>`},
		"any relation":      {space + strings.Replace(struckIn, ">∈<", ">≅<", 1) + space, `<mo lspace="0.278em" rspace="0.278em">≇</mo>`},
		"no single one":     {strings.Replace(struckIn, ">∈<", ">:=<", 1), strings.Replace(struckIn, ">∈<", ">:=<", 1)},
		"not equiv":         {slash("≡"), `<mo lspace="0.278em" rspace="0.278em">≢</mo>`},
		"not subseteq":      {slash("⊆"), `<mo lspace="0.278em" rspace="0.278em">⊈</mo>`},
		"not vdash_x": {
			`<mo lspace="0.278em" rspace="0">` + solidus + `</mo><msub><mo lspace="0" rspace="0.278em">⊢</mo><mi>𝑥</mi></msub>`,
			`<msub><mo lspace="0.278em" rspace="0.278em">⊬</mo><mi>𝑥</mi></msub>`,
		},
		"not <": {slash("&lt;"), `<mo lspace="0.278em" rspace="0.278em">≮</mo>`},
		"not cong": {
			`<mo lspace="0.278em" rspace="0">` + solidus + `</mo><mo rspace="0.278em" stretchy="false">≅</mo>`,
			`<mo lspace="0.278em" rspace="0.278em" stretchy="false">≇</mo>`,
		},
		"not exists, set apart": {
			`<mo lspace="0" rspace="0">` + solidus + `</mo><mo lspace="0.278em" rspace="0">∃</mo>`,
			`<mo lspace="0" rspace="0">` + solidus + `</mo><mo lspace="0.278em" rspace="0">∃</mo>`,
		},
		"no such character":  {slash("≐"), slash("≐")},
		"space between":      {strings.Replace(slash("≡"), `rspace="0"`, `rspace="0.278em"`, 1), strings.Replace(slash("≡"), `rspace="0"`, `rspace="0.278em"`, 1)},
		"a wider struck box": {strings.Replace(struckIn, "6.641780", "9.641780", 1), strings.Replace(struckIn, "6.641780", "9.641780", 1)},
		"a plain slash":      {`<mi>𝑘</mi><mo>/</mo><mi>𝑙</mi><mo>∈</mo>`, `<mi>𝑘</mi><mo>/</mo><mi>𝑙</mi><mo>∈</mo>`},
	} {
		t.Run(name, func(t *testing.T) {
			if got := CollapseNegations(test.source); got != test.want {
				t.Fatalf("got  %s\nwant %s", got, test.want)
			}
		})
	}
}
