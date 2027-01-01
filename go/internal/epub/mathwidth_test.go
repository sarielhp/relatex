package epub

import (
	"strings"
	"testing"
)

// The widths are Chromium's in Latin Modern Math at a text size of 16 px: mathWidth is an estimate near them.
func TestMathWidth(t *testing.T) {
	const frac = `<mfrac><mrow><mi>𝑎</mi><mo lspace="0.222em" rspace="0.222em">+</mo><mi>𝑏</mi></mrow><mn>2</mn></mfrac>`
	for name, test := range map[string]struct {
		math string
		want int
	}{
		"letters":            {`<mi>𝑎</mi><mi>𝑏</mi>`, 1000},
		"a relation":         {`<mi>𝑎</mi><mo lspace="0.278em" rspace="0.278em">=</mo><mi>𝑏</mi>`, 2356},
		"scripts share":      {`<msubsup><mi>𝑎</mi><mi>𝑏</mi><mrow><mn>1</mn><mn>2</mn></mrow></msubsup>`, 550 + 710 + 60},
		"a fraction":         {frac, 550 + 1244 + 450 + 240},
		"a grown fence":      {`<mo>(</mo>` + frac + `<mo>)</mo>`, 550 + 1244 + 450 + 240 + 2*750},
		"a fence kept small": {`<mo stretchy="false">(</mo>` + frac + `<mo stretchy="false">)</mo>`, 550 + 1244 + 450 + 240 + 2*400},
		"its given width":    {`<mpadded width="12pt"><mi>𝑎</mi></mpadded><mspace width="0.5em"/>`, 1500},
		"widest of a column": {`<mtable><mtr><mtd><mi>𝑎</mi></mtd><mtd><mi>𝑏</mi></mtd></mtr><mtr><mtd><mn>10</mn></mtd></mtr></mtable>`, 550 + 1000 + 450 + 1000},
		"past its width":     {`<mtable><mtr><mtd><mpadded width="0pt"><mi>aaaaaaaaaa</mi></mpadded></mtd></mtr><mtr><mtd><mi>𝑎</mi></mtd><mtd><mi>𝑏</mi></mtd></mtr></mtable>`, 550 + 1000 + 5000},
		"a matrix":           {`<mo style="width:0.875em">(</mo><mspace width="0pt" style="margin-inline-start:-6pt"/><mtable><mtr><mtd><mn>1</mn></mtd><mtd><mn>2</mn></mtd></mtr></mtable><mspace width="0pt" style="margin-inline-start:-6pt"/><mo style="width:0.875em">)</mo>`, 2*875 - 1000 + 2*1500},
		"moved, then more":   {`<mpadded width="0pt" lspace="12pt"><mi>𝑎</mi></mpadded><mi>𝑏</mi>`, 1550},
		"no annotation":      {`<semantics><mi>𝑎</mi><annotation encoding="application/x-tex">a a a</annotation></semantics>`, 550},
	} {
		p := preparePage(`<html><head><title>t</title></head><body><math display="block">` + test.math + `</math></body></html>`)
		if got := contentWidth(p.body); got != test.want {
			t.Errorf("%s: %d, want %d", name, got, test.want)
		}
	}
}

// A list, a theorem and a number before the formula leave less room; the same formula fits the bare column.
func TestTheColumnNarrowsWithItsBlocks(t *testing.T) {
	display := func(before, after string) string {
		return `<div class="display_math">` + before + `<span data-kind="math"><math display="block"><mi>` + strings.Repeat("a", 29) +
			`</mi></math></span>` + after + `</div>`
	}
	const number = `<span data-kind="text">(7)</span>`
	// The last row of an alignment holds only its number and is as wide as the others (papers6/0998).
	row := func(attributes string) string {
		return `<div class="display_math" ` + attributes + `><span data-kind="math"><math display="block"><mtext>(95)</mtext></math></span></div>`
	}
	for body, want := range map[string]bool{
		display("", ""):     false,
		display("", number): false,
		display(number, ""): true,
		row(`data-aligned-row="" style="--left:48em;--relation:0em;--row:50.808em;--number:2.6em"`):                  true,
		row(`data-aligned-row="" style="--left:3em;--row:9.5em"`):                                                    false,
		row(`style="--row:50.808em"`):                                                                                false,
		`<ol><li>` + display("", "") + `</li></ol>`:                                                                  true,
		`<div class="theorem">` + display("", "") + `</div>`:                                                         true,
		`<div class="proof">` + display("", "") + `</div>`:                                                           true,
		`<dl><dd class="description-body">` + display("", "") + `</dd></dl>`:                                         false,
		`<div class="theorem"><p>x</p></div>` + display("", ""):                                                      false,
		`<div class="theorem" aria-hidden="true">` + display("", "") + `</div>`:                                      false,
		`<ul><li><p><span data-kind="math"><math><mi>aaaaaaaaaaaaaaaaaaaaaaaaaaaaa</mi></math></span></p></li></ul>`: true,
	} {
		p := preparePage(`<html><head><title>t</title></head><body>` + body + `</body></html>`)
		out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
		if strings.Contains(out, `tabindex="0"`) != want {
			t.Errorf("focusable is not %v: %s", want, body)
		}
		if strings.Contains(out, "scrollable") {
			t.Errorf("a formula that may fit is called scrollable: %s", out)
		}
	}
}
