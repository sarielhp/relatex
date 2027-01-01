package mathexport

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
)

// inBoxes is a period in a box of its own, as elsarticle sets those of \vdots.
const inBoxes = `<mpadded depth="0.1pt" height="1pt" width="2.5pt"><mpadded depth="0pt" height="0pt" lspace="0pt" voffset="0pt" width="0pt"><mrow><mo lspace="0" rspace="0">.</mo></mrow></mpadded></mpadded>`

// \ddots was read as three points in the middle of a matrix, and \vdots too where a class sets its periods in boxes (papers4/1014).
func TestThreePeriodsAreOneSign(t *testing.T) {
	const gap = `<mspace width="0.111em"/>`
	raised := func(height string) string {
		return `<mpadded depth="0pt" height="9pt" voffset="` + height + `" width="3pt">` + inBoxes + `</mpadded>`
	}
	stacked := sized("2.5pt", `<mrow>`+pinned("0pt", "8pt", inBoxes)+pinned("0pt", "4pt", inBoxes)+pinned("0pt", "0pt", inBoxes)+`</mrow>`)
	for name, test := range map[string]struct{ source, sign, attributes string }{
		"vertical":           {stacked, "⋮", `voffset='2.000000pt'`},
		"in small letters":   {strings.ReplaceAll(stacked, `<mrow><mo lspace="0" rspace="0">.</mo></mrow>`, `<mstyle scriptlevel="0"><mrow><mo lspace="0" rspace="0">.</mo></mrow></mstyle>`), "⋮", `voffset='2.000000pt'`},
		"diagonal":           {raised("7pt") + gap + raised("4pt") + gap + raised("1pt"), "⋱", `height='9pt' voffset='2.000000pt' width='9.000000pt'`},
		"upwards":            {raised("1pt") + gap + raised("4pt") + gap + raised("7pt"), "", ""},
		"at two distances":   {raised("7pt") + gap + raised("5pt") + gap + raised("1pt"), "", ""},
		"with commas":        {raised("7pt") + `<mo>,</mo>` + raised("4pt") + `<mo>,</mo>` + raised("1pt"), "", ""},
		"beside each other":  {raised("1pt") + gap + raised("1pt") + gap + raised("1pt"), "", ""},
		"with another space": {raised("7pt") + gap + raised("4pt") + `<mspace width="1em"/>` + raised("1pt"), "", ""},
	} {
		root := ParsePaper(mathOpen + `<mrow><mi>a</mi>` + test.source + `</mrow></math>`)
		cleanSpeech(root)
		got := root.String()
		if test.sign == "" {
			if strings.ContainsAny(got, "⋮⋱") || strings.Count(got, ">.<") != 3 {
				t.Errorf("%s: %s", name, got)
			}
		} else if strings.Count(got, test.sign) != 1 || strings.Contains(got, ">.<") || !strings.Contains(got, test.attributes) {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// The blank above \ddots is in the distance of a row that the document records (papers/0157), and in no other (papers3/0595).
func TestTheBlankAboveSlopedDotsCountsOnce(t *testing.T) {
	const gap = `<mspace width="0.111em"/>`
	period := func(height string) string {
		return `<mpadded depth="0pt" height="14pt" voffset="` + height + `" width="3pt">` + inBoxes + `</mpadded>`
	}
	source := mathOpen + `<mtable><mtr><mtd><mrow>` + period("7pt") + gap + period("4pt") + gap + period("1pt") + `</mrow></mtd></mtr></mtable></math>`
	for _, test := range []struct {
		rows []mathml.ArrayRow
		want string
	}{
		{nil, "height='14pt'"},
		{[]mathml.ArrayRow{{Path: "/math/mtable[1]/mtr[1]", Height: "1.25em", Depth: "0.28em"}}, "height='8.500000pt'"},
	} {
		root := ParsePaper(source)
		SetArrayRows(root, test.rows)
		cleanSpeech(root)
		if got := root.String(); !strings.Contains(got, test.want) || !strings.Contains(got, "⋱") {
			t.Errorf("want %s: %s", test.want, got)
		}
	}
}
