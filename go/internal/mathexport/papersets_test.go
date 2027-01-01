package mathexport

import (
	"strings"
	"testing"
)

const testBar = `<mo stretchy="false">|</mo>`

func barWith(low string) string { return `<msub>` + testBar + low + `</msub>` }

func line(parts ...string) string { return `<math><mrow>` + strings.Join(parts, "") + `</mrow></math>` }

// papers3/0853, papers6/1048: heard as "sigma evaluated at cap u" though the paper writes x ∈ U.
func TestABarWithASetOfThePaperRestricts(t *testing.T) {
	const (
		x, in, sigma = `<mi>𝑥</mi>`, `<mo>∈</mo>`, `<mi>𝜎</mi>`
		u, v         = `<mi>𝑈</mi>`, `<mi>𝑉</mi>`
		uj           = `<msub><mi>𝑈</mi><mi>𝑗</mi></msub>`
		uh           = `<msup><mi>𝑈</mi><mi>ℎ</mi></msup>`
		argument     = `<mrow><mo>(</mo><mi>Ω</mi><mo>)</mo></mrow>`
		slope        = `<mfrac><mi>𝑎</mi><mi>𝑡</mi></mfrac>`
	)
	for name, test := range map[string]struct {
		paper     []string
		formula   string
		restricts bool
	}{
		"a set":                      {[]string{line(x, in, u)}, line(sigma, barWith(u)), true},
		"by an index":                {[]string{line(x, in, u)}, line(sigma, barWith(uj)), true},
		"of an index":                {[]string{line(x, in, uj)}, line(sigma, barWith(u)), true},
		"under a subset sign":        {[]string{line(u, `<mo>⊂</mo>`, v)}, line(sigma, barWith(u)), true},
		"in the text":                {[]string{line(sigma)}, line(sigma, barWith(u)), false},
		"another letter":             {[]string{line(x, in, v)}, line(sigma, barWith(u)), false},
		"a point":                    {[]string{line(u, in, v)}, line(sigma, barWith(u)), false},
		"as often a point as a set":  {[]string{line(u, in, v), line(x, in, u)}, line(sigma, barWith(u)), false},
		"a space over a domain":      {[]string{line(x, in, uh, argument)}, line(sigma, barWith(u)), false},
		"the same raised term":       {[]string{line(x, in, uh)}, line(sigma, barWith(uh)), true},
		"a function's values":        {[]string{line(x, in, u, argument)}, line(sigma, barWith(u)), false},
		"a small letter":             {[]string{line(x, in, `<mi>𝑢</mi>`)}, line(sigma, barWith(`<mi>𝑢</mi>`)), false},
		"a norm":                     {[]string{line(x, in, u)}, line(testBar, sigma, barWith(u)), false},
		"a derivative":               {[]string{line(x, in, u)}, line(slope, barWith(u)), false},
		"a grown bar":                {[]string{line(x, in, u)}, line(`<msub><mrow>`, sigma, testBar+`</mrow>`, u, `</msub>`), true},
		"a grown bar at a point":     {[]string{line(x, in, v)}, line(`<msub><mrow>`, sigma, testBar+`</mrow>`, u, `</msub>`), false},
		"an element inside of a row": {[]string{line(`<mo>(</mo><mrow>`, x, in, `</mrow>`, u, `<mo>)</mo>`)}, line(sigma, barWith(u)), true},
	} {
		sets := PaperLettersOf(append(test.paper, test.formula))
		root := ParseRaw(test.formula)
		MarkPaperLetters(root, sets)
		page := ProjectPageMeanings(root, map[string]any{}, nil, "", nil, func(string) string { return "" })
		for output, text := range map[string]string{"page": page, "PDF": EmbeddedIn(test.formula, sets)} {
			if got := strings.Contains(text, "_restricted,_to,$low"); got != test.restricts {
				t.Errorf("%s, %s: %s", name, output, text)
			}
		}
	}
	if sets := PaperLettersOf([]string{line(x, in, u)}); sets.sets != nil {
		t.Errorf("no bar in the paper: %v", sets)
	}
}
