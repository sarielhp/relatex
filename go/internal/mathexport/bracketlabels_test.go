package mathexport

import (
	"strings"
	"testing"
)

// Heard before: "open paren x close paren to the cap t-th power", 250 times in 14 of 160 papers, and "raised to the top power".
func TestLabelsOnBrackets(t *testing.T) {
	const (
		label = "_(_open,_paren,$body,_close,_paren,_super,$high,_end,_super)"
		body  = `<mo stretchy="false">(</mo><mi>𝐴</mi><mo>+</mo><mi>𝐵</mi>`
	)
	transposed := strings.Replace(label, "_super,$high,_end,_super", "_transpose", 1)
	for name, form := range map[string]struct{ raised, want string }{
		"a transpose":          {`<mi>𝖳</mi>`, transposed},
		"its sign":             {`<mo>⊺</mo>`, transposed},
		"a tangential part":    {`<mo>⊤</mo>`, strings.Replace(label, "_super,$high,_end,_super", "$high", 1)},
		"an italic T":          {`<mi>𝑇</mi>`, label},
		"a word":               {`<mtext>diag</mtext>`, label},
		"a word of letters":    {letters("ord"), ""},
		"a known word":         {`<mrow><mi>o</mi><mi>b</mi><mi>s</mi></mrow>`, label},
		"a perp":               {`<mo>⊥</mo>`, strings.Replace(label, "_super,$high,_end,_super", "$high", 1)},
		"a label in brackets":  {testIndex, strings.Replace(label, "$high,_end", "_open,_paren,$high,_close,_paren,_end", 1)},
		"a letter":             {`<mi>𝑛</mi>`, ""},
		"a capital":            {`<mi>𝑁</mi>`, ""},
		"a number":             {`<mn>2</mn>`, ""},
		"an inverse":           {`<mrow><mo>−</mo><mn>1</mn></mrow>`, ""},
		"an ending of a count": {`<mtext>st</mtext>`, "_(_open,_paren,$body,_close,_paren,_st)"},
	} {
		got := namesIn(body + `<msup><mo stretchy="false">)</mo>` + form.raised + `</msup>`)
		if got != form.want {
			t.Errorf("%s: %q, want %q", name, got, form.want)
		}
	}
	if got := namesIn(`<mo stretchy="false">{</mo><mi>𝐴</mi><msup><mo stretchy="false">}</mo><mi>𝑇</mi></msup>`); got != "" {
		t.Errorf("braces: %q", got)
	}
}
