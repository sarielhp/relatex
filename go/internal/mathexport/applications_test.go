package mathexport

import (
	"strings"
	"testing"
)

// Heard before: "f times, open paren x close paren squared", 627 times in 44 of 160 papers.
func TestArgumentsWithAScriptBehindThem(t *testing.T) {
	const (
		f, x, open = `<mi>𝑓</mi>`, `<mi>𝑥</mi>`, `<mo stretchy="false">(</mo>`
		squared    = `<msup><mo stretchy="false">)</mo><mn>2</mn></msup>`
		shut       = `<mo stretchy="false">)</mo>`
		sign       = "<mo>\u2061</mo>"
	)
	comma, bar, plus := `<mo>,</mo>`, `<mo stretchy="false">|</mo>`, `<mo>+</mo>`
	for name, form := range map[string]struct {
		name, behind string
		applied      bool
	}{
		"a letter":            {f, open + x + squared, true},
		"an index":            {`<msub>` + f + `<mi>𝑎</mi></msub>`, open + x + squared, true},
		"a prime":             {`<msup>` + f + `<mo>′</mo></msup>`, open + x + squared, true},
		"an accent":           {`<mover accent="true">` + f + `<mo>^</mo></mover>`, open + x + squared, true},
		"a lower script":      {f, open + x + `<msub>` + shut + `<mi>𝑖</mi></msub>`, true},
		"a group":             {f, `<msup><mrow>` + open + x + shut + `</mrow><mn>2</mn></msup>`, true},
		"a number":            {f, open + `<mn>0</mn>` + squared, true},
		"a list":              {f, open + x + plus + x + comma + x + squared, true},
		"a condition":         {f, open + x + bar + x + squared, true},
		"a function of it":    {f, open + f + open + x + shut + squared, true},
		"square brackets":     {`<mi>𝔼</mi>`, `<mo>[</mo>` + x + `<msup><mo>]</mo><mn>2</mn></msup>`, true},
		"a ring":              {`<mi>𝑘</mi>`, `<mo>[</mo>` + x + `<msup><mo>]</mo><mi>𝐺</mi></msup>`, false},
		"a ring in a group":   {`<mi>𝑘</mi>`, `<msup><mrow><mo>[</mo>` + x + `<mo>]</mo></mrow><mi>𝐺</mi></msup>`, false},
		"a labelled function": {f, open + `<msubsup>` + f + `<mi>𝑘</mi><mrow><mo>[</mo><mi>𝑖</mi><mo>]</mo></mrow></msubsup>` + open + x + shut + squared, true},
		"between two alike":   {open + f + open + x + shut + squared + f, open + f + open + x + shut + squared, false},
		"no script":           {f, open + x + shut, false},
		"a sum":               {f, open + x + plus + x + squared, false},
		"a product":           {f, open + x + x + squared, false},
		"a power":             {f, open + `<msup>` + x + `<mn>2</mn></msup>` + squared, false},
		"a function of a sum": {f, open + f + open + x + plus + x + shut + squared, false},
		"a length":            {f, open + bar + x + bar + squared, false},
		"a length's power":    {f, open + x + plus + bar + x + `<msup>` + bar + `<mi>𝛼</mi></msup>` + plus + x + squared, false},
		"a factor's power":    {`<msup>` + f + `<mn>2</mn></msup>`, open + x + squared, false},
		"a number before":     {`<mn>2</mn>`, open + x + squared, false},
		"π":                   {`<mi>𝜋</mi>`, open + `<mn>5</mn>` + squared, false},
		"the power rule":      {`<mi>𝑛</mi>`, open + f + open + x + shut + `<msup>` + shut + `<mrow><mi>𝑛</mi><mo>−</mo><mn>1</mn></mrow></msup>`, false},
		"unlike brackets":     {f, open + x + `<msup><mo>]</mo><mn>2</mn></msup>`, false},
	} {
		root := ParseRaw(`<math><mrow>` + form.name + form.behind + `</mrow></math>`)
		heardWhole(root)
		if got := strings.Contains(root.String(), sign); got != form.applied {
			t.Errorf("%s: %v, %s", name, got, root)
		}
		if again := root.String(); !heardWhole(root) && root.String() != again {
			t.Errorf("%s: changed again to %s", name, root)
		}
	}
}

// Heard before: "lambda of x times y", 178 times in 14 of 160 papers.
func TestTheResultOfAFunctionApplied(t *testing.T) {
	const (
		open, shut = `<mo stretchy="false">(</mo>`, `<mo stretchy="false">)</mo>`
		pair       = `<mi>𝑠</mi><mo>,</mo><mi>𝑡</mi>`
		sum        = `<mi>𝑎</mi><mo>+</mo><mi>𝑏</mi>`
	)
	big := func(bracket string) string {
		return `<mpadded width="5pt"><mpadded width="5pt"><mrow>` + bracket + `<mspace width="0pt"/><mspace width="0pt"/></mrow></mpadded></mpadded>`
	}
	for name, form := range map[string]struct {
		body string
		want bool
	}{
		"in large brackets":    {`<mi>𝛼</mi>` + big(open) + pair + big(shut) + `<mrow>` + open + `<mi>𝑣</mi>` + shut + `</mrow>`, true},
		"a letter":             {`<mi>𝜆</mi>` + open + `<mi>𝑥</mi>` + shut + open + `<mi>𝑦</mi>` + shut, true},
		"a pair":               {`<mi>𝛼</mi>` + open + pair + shut + open + `<mi>𝑣</mi>` + shut, true},
		"with a power":         {`<mi>𝜆</mi>` + open + `<mi>𝑥</mi>` + shut + open + `<mi>𝑦</mi><msup>` + shut + `<mn>2</mn></msup>`, true},
		"a vector behind":      {`<mi>𝑏</mi>` + open + `<mi>𝑡</mi>` + shut + open + `<mi>𝑋</mi>` + open + `<mi>𝑡</mi>` + shut + `<mo>,</mo><mi>𝑌</mi>` + shut, false},
		"a sum behind":         {`<mi>𝜆</mi>` + open + `<mi>𝑥</mi>` + shut + open + sum + shut, false},
		"a sum in front":       {`<mi>𝜆</mi>` + open + sum + shut + open + `<mi>𝑦</mi>` + shut, false},
		"no function":          {`<mo>+</mo>` + open + `<mi>𝑥</mi>` + shut + open + `<mi>𝑦</mi>` + shut, false},
		"a number of the pi's": {`<mi>𝜋</mi>` + open + `<mi>𝑥</mi>` + shut + open + `<mi>𝑦</mi>` + shut, false},
		"nothing behind":       {`<mi>𝜆</mi>` + open + `<mi>𝑥</mi>` + shut, false},
	} {
		root := ParseRaw(`<math><mrow>` + form.body + `</mrow></math>`)
		heardWhole(root)
		if got := strings.Contains(root.String(), "\u2061"+`</mo><mo stretchy='false'>(`) || strings.Contains(root.String(), "\u2061"+`</mo><mrow><mo stretchy='false'>(`); got != form.want {
			t.Errorf("%s: %v, %s", name, got, root)
		}
	}
}
