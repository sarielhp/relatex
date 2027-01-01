package mathexport

import (
	"strings"
	"testing"
)

// Heard before: "the integral of vertical line, f of x minus f of y, divides, cap k".
func TestLengthsHaveARowBesideOtherThings(t *testing.T) {
	const (
		bar    = `<mo stretchy="false">|</mo>`
		minus  = `<mo lspace="0" rspace="0">−</mo>`
		plus   = `<mo lspace="0" rspace="0">+</mo>`
		square = `<msup>` + bar + `<mn>2</mn></msup>`
		less   = `<mo lspace="0" rspace="0">&lt;</mo>`
		x, y   = `<mi>𝑥</mi>`, `<mi>𝑦</mi>`
		pair   = bar + x + minus + y + bar
		box    = `<mpadded width="4pt"><mrow><mo fence="true" minsize="2em" maxsize="2em" stretchy="true">%s</mo><mspace width="0"></mspace></mrow></mpadded>`
	)
	sized := func(sign string) string { return strings.Replace(box, "%s", sign, 1) }
	condition := `<mi>𝑃</mi>` + sized("(") + x + bar + y + sized(")")
	big := sized("|") + x + minus + y + sized("|")
	for name, form := range map[string]struct {
		body string
		rows int
	}{
		"before a letter":             {pair + y, 1},
		"behind an integral":          {`<msub><mo>∫</mo><mi>𝐷</mi></msub>` + pair, 1},
		"behind a letter":             {x + pair, 1},
		"around an integral":          {x + bar + `<mo>∫</mo>` + y + bar, 1},
		"two of them":                 {pair + pair, 2},
		"behind a condition":          {`<mo stretchy="false">{</mo>` + x + bar + bar + x + bar + less + y + `<mo stretchy="false">}</mo>`, 1},
		"sized bars":                  {y + big + y, 1},
		"sized with a power":          {y + sized("|") + x + `<msup>` + sized("|") + y + `</msup>` + minus + y, 1},
		"in sized brackets":           {`<mi>𝑃</mi>` + sized("(") + pair + less + y + sized(")"), 1},
		"sized conditions":            {condition + condition, 0},
		"a sized index":               {x + sized("|") + y + `<msub>` + sized("|") + y + `</msub>` + y, 1},
		"bars that grow":              {y + strings.ReplaceAll(big, `maxsize="2em"`, "") + y, 0},
		"nested behind a sum":         {bar + x + plus + bar + y + bar + plus + x + bar + less + y, 2},
		"nested at the start":         {bar + bar + x + bar + minus + y + bar + y, 2},
		"nested squares":              {bar + x + minus + `<mrow>` + bar + y + square + `</mrow>` + bar + y, 1},
		"two with powers":             {x + bar + y + square + `<mo>×</mo>` + x + bar + y + square, 2},
		"only dots with powers":       {x + bar + `<mo>⋅</mo>` + square + `<mo>×</mo>` + x + bar + `<mo>⋅</mo>` + square, 0},
		"in a set in a length":        {bar + `<mo stretchy="false">{</mo>` + x + `<mo>:</mo>` + bar + x + bar + less + y + `<mo stretchy="false">}</mo>` + bar, 1},
		"a set of lengths":            {testOpen + bar + x + bar + less + y + bar + y + testShut, 1},
		"typed norms":                 {bar + bar + x + bar + bar + less + bar + bar + y + bar + bar, 0},
		"a typed norm in a sum":       {bar + bar + x + bar + bar + y + plus + bar + x + bar + y, 1},
		"a list with dots":            {testOpen + x + bar + `<mrow><mo>⋅</mo><mo>⋅</mo><mo>⋅</mo></mrow>` + bar + y + testShut, 0},
		"two divisors":                {x + bar + y + `<mo>⇒</mo>` + x + bar + y, 0},
		"beside a restriction":        {x + `<msub>` + bar + `<mi>𝐷</mi></msub>` + plus + bar + y + bar + x, 0},
		"a ket beside a length":       {bar + x + `<mo stretchy="false">⟩</mo>` + plus + bar + y + bar + x, 1},
		"a half open interval too":    {`<mo stretchy="false">[</mo>` + x + `<mo>,</mo>` + y + testShut + bar + y + bar + x, 1},
		"behind a norm in a space":    {bar + bar + x + bar + `<msub>` + bar + `<mrow><msub><mi>𝐶</mi><mn>0</mn></msub><mo stretchy="false">(</mo><mi>ℝ</mi><mo stretchy="false">)</mo></mrow></msub>` + less + pair + y, 1},
		"alone":                       {pair, 0},
		"a condition":                 {`<mi>𝑃</mi>` + testOpen + x + bar + y + testShut, 0},
		"two conditions":              {testOpen + x + bar + y + testShut + testOpen + x + bar + y + testShut, 0},
		"a list":                      {bar + x + `<mo>,</mo>` + y + bar + y, 0},
		"a matrix element":            {`<mo stretchy="false">⟨</mo>` + x + bar + `<mi>𝐴</mi>` + bar + y + `<mo stretchy="false">⟩</mo>`, 0},
		"a ket":                       {bar + x + `<mo stretchy="false">⟩</mo><mo stretchy="false">⟨</mo>` + y + bar, 0},
		"a function without argument": {x + bar + `<mi>det</mi><msub>` + bar + y + `</msub>`, 1},
		"an operator":                 {bar + `<mo>∇</mo>` + bar + y, 0},
	} {
		root := ParseRaw(`<math><mrow>` + form.body + `</mrow></math>`)
		before := strings.Count(root.String(), "<mrow")
		pairedBars(root.Elements()[0])
		if got := strings.Count(root.String(), "<mrow") - before; got != form.rows {
			t.Errorf("%s: %d rows, want %d", name, got, form.rows)
		}
	}
}

// |∫|x| y|² z was grouped from the last bar of the inner length to the power: "the absolute value of y, squared" (papers5/1514).
func TestAPowerOnTheBarOfTheOuterLength(t *testing.T) {
	const bar, x, y = `<mo stretchy="false">|</mo>`, `<mi>𝑥</mi>`, `<mi>𝑦</mi>`
	for _, sign := range []string{"∫", "∑"} {
		root := ParseRaw(`<math><mrow>` + bar + `<mo>` + sign + `</mo>` + bar + x + bar + y + `<msup>` + bar + `<mn>2</mn></msup>` + y + `</mrow></math>`)
		row := root.Elements()[0]
		if scriptedBars(row) {
			t.Errorf("%s: grouped from the wrong bar: %s", sign, root)
		}
		pairedBars(row)
		if got := root.String(); strings.Count(got, "<mrow") != 3 || !strings.Contains(got, `</mo>`+"<mrow>"+`<mo stretchy='false'>|</mo>`+x+`<mo stretchy='false'>|</mo></mrow>`) {
			t.Errorf("%s: no rows for both lengths: %s", sign, got)
		}
	}
}

// ||x|^2 y| with sized inner bars was grouped from the first bar to the power, and heard "the absolute value of vertical line" (papers2/0268).
func TestAPowerOnASizedBarClosesTheSizedOne(t *testing.T) {
	const (
		bar   = `<mo stretchy="false">|</mo>`
		sized = `<mpadded width="4pt"><mrow><mo fence="true" minsize="2em" maxsize="2em" stretchy="true">|</mo><mspace width="0"></mspace></mrow></mpadded>`
		inner = sized + `<mi>𝑥</mi><msup>` + sized + `<mn>2</mn></msup>`
	)
	root := ParseRaw(`<math><mrow>` + bar + inner + `<mi>𝑦</mi>` + sized + `</mrow></math>`)
	row := root.Elements()[0]
	if scriptedBars(row) {
		t.Errorf("grouped from the wrong bar: %s", root)
	}
	pairedBars(row)
	if got := root.String(); !strings.Contains(got, `<mo stretchy='false'>|</mo><mrow><mpadded`) || !strings.Contains(got, `</msup></mrow><mi>𝑦</mi>`) {
		t.Errorf("no row for the inner length: %s", got)
	}
}
