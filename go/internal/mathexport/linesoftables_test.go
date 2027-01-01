package mathexport

import (
	"strings"
	"testing"
)

// Heard before: "array of; row 1; column 1; empty, column 2; is less than or equal to b".
func TestDisplaysAreReadAsLines(t *testing.T) {
	const row = `<mtr><mtd><mi>a</mi></mtd><mtd><mo>≤</mo><mi>b</mi></mtd></mtr>`
	for name, form := range map[string]struct {
		attributes, before, after string
		lines                     bool
	}{
		"align":                    {`class="align"`, "", "", true},
		"an align before a brace":  {`class="align"`, "", `<mo>}</mo>`, true},
		"split":                    {`columnalign="right left"`, `<mi>x</mi><mo>=</mo>`, `<mo>.</mo>`, true},
		"two alignments in one":    {`columnalign="right left right left"`, "", "", true},
		"a stack of conditions":    {`columnalign="center"`, "", "", true},
		"cases":                    {`columnalign="left left"`, `<mo>{</mo>`, "", false},
		"aligned behind a brace":   {`columnalign="right left"`, `<mo>{</mo>`, "", false},
		"a vector":                 {`columnalign="center"`, `<mo>(</mo>`, `<msup><mo>)</mo><mi>T</mi></msup>`, false},
		"an array without a frame": {`columnalign="center center"`, "", "", false},
	} {
		root := ParseRaw(`<math><mrow>` + form.before + `<mtable ` + form.attributes + `>` + row + `</mtable>` + form.after + `</mrow></math>`)
		heardWhole(root)
		if got := strings.Contains(root.String(), linesIntent); got != form.lines {
			t.Errorf("%s: lines %v", name, got)
		}
	}
}

// Two equations beside each other would run together, and a table of values would become a calculation.
func TestTablesThatAreNoLines(t *testing.T) {
	cell := func(parts ...string) string {
		row := "<mtr>"
		for _, part := range parts {
			row += "<mtd>" + part + "</mtd>"
		}
		return row + "</mtr>"
	}
	const a, le, minus, two = `<mi>a</mi>`, `<mo>≤</mo><mi>b</mi>`, `<mo>−</mo><mn>1</mn>`, `<mn>2</mn>`
	for name, form := range map[string]struct {
		table string
		lines bool
	}{
		"two equations beside each other": {`<mtable class="align">` + cell(a, le, minus, le) + `</mtable>`, false},
		"a remark beside an equation":     {`<mtable class="align">` + cell(a, le, "", `<mtext>by (3)</mtext>`) + `</mtable>`, true},
		"a remark in the third cell":      {`<mtable columnalign="right left right left">` + cell(a, le, `<mtext>if</mtext>`, a) + `</mtable>`, true},
		"an equation in three cells":      {`<mtable class="eqnarray">` + cell(a, `<mo>≤</mo>`, a) + `</mtable>`, true},
		"values":                          {`<mtable columnalign="right left">` + cell(a, minus) + cell(two, two) + `</mtable>`, false},
		"no gap between the columns":      {`<mtable columnalign="right left" columnspacing="0.0000em">` + cell(a, a) + `</mtable>`, true},
		"no gap before a minus":           {`<mtable columnalign="right left" columnspacing="0.0000em">` + cell(a, minus) + `</mtable>`, false},
		"a gap between the columns":       {`<mtable columnalign="right left" columnspacing="1em">` + cell(a, a) + `</mtable>`, false},
		"a sign written as a letter":      {`<mtable columnalign="right left">` + cell(`<mi>≤</mi>`, minus) + `</mtable>`, true},
		"the sign ends the first cell":    {`<mtable columnalign="right left">` + cell(a+`<mo>+</mo>`, two) + cell("", minus) + `</mtable>`, true},
		"a block of a matrix": {`<mrow><mo>[</mo><mtable columnalign="center center">` + cell(`<mtable columnalign="center">`+cell(a)+`</mtable>`, a) +
			`</mtable><mo>]</mo></mrow>`, false},
		"a stack in a matrix": {`<mrow><mo>[</mo><mtable columnalign="center">` + cell(`<munder><mo>∑</mo><mtable columnalign="center">`+cell(a)+
			`</mtable></munder>`) + `</mtable><mo>]</mo></mrow>`, true},
		"a power of a vector": {`<mrow><mo>(</mo><msup><mtable columnalign="center">` + cell(a) + `</mtable><mi>T</mi></msup><mo>)</mo></mrow>`, false},
	} {
		root := ParseRaw(`<math>` + form.table + `</math>`)
		heardWhole(root)
		if got := strings.Contains(root.String(), linesIntent); got != form.lines {
			t.Errorf("%s: lines %v", name, got)
		}
	}
}
