package mathml

import "testing"

// A typed pair of backticks in math ligates to one opening double quote in the PDF, and a
// single one to an opening single quote (books/0007's align): LuaMML spells each grave plain
// in a foreign roman family, so the pair collapses and the single follows. The collapse reads
// the token element, not one serialized spelling: any attributes and any token name do.
func TestCollapseOpenQuotes(t *testing.T) {
	grave := func(name, attributes string) string {
		return "<" + name + attributes + ">`</" + name + ">"
	}
	for _, test := range []struct{ source, want string }{
		{grave("mi", ` mathvariant="normal"`) + grave("mi", ` mathvariant="normal"`) + `<mi>𝑏</mi>`,
			`<mi mathvariant="normal">“</mi><mi>𝑏</mi>`},
		{grave("mi", "") + `<mi>𝑏</mi>`, `<mi>‘</mi><mi>𝑏</mi>`},
		{grave("mi", ` mathvariant="normal"`) + grave("mi", ` mathvariant="normal"`) + grave("mi", ` mathvariant="normal"`),
			`<mi mathvariant="normal">“</mi><mi mathvariant="normal">‘</mi>`},
		{grave("mo", "") + grave("mo", ""), `<mo>“</mo>`},
		{grave("mtext", "") + grave("mtext", ""), `<mtext>“</mtext>`},
		// Mismatched tags/attributes stay separate single quotes; monospace and accent tokens keep literal backticks.
		{grave("mo", "") + grave("mo", ` class="x"`), `<mo>‘</mo><mo class="x">‘</mo>`},
		{grave("mi", "") + grave("mtext", ""), `<mi>‘</mi><mtext>‘</mtext>`},
		{grave("mi", ` mathvariant="monospace"`) + grave("mi", ` mathvariant="monospace"`),
			grave("mi", ` mathvariant="monospace"`) + grave("mi", ` mathvariant="monospace"`)},
		{grave("mo", ` accent="true"`), grave("mo", ` accent="true"`)},
		{grave("mo", ` stretchy="true"`), grave("mo", ` stretchy="true"`)},
		{`<mover><mi>G</mi>` + grave("mo", "") + `</mover>`, `<mover><mi>G</mi>` + grave("mo", "") + `</mover>`},
		// A non-adjacent token is its own quote, and a token cut off from its closing tag is none.
		{grave("mi", "") + `<mi>𝑥</mi>` + grave("mi", ""), `<mi>‘</mi><mi>𝑥</mi><mi>‘</mi>`},
		{`<mi>a<mi>b</mi>`, `<mi>a<mi>b</mi>`},
		{`<mi>𝑥</mi>`, `<mi>𝑥</mi>`},
		{`<mi mathvariant="normal">‘</mi>`, `<mi mathvariant="normal">‘</mi>`},
	} {
		if got := CollapseOpenQuotes(test.source); got != test.want {
			t.Errorf("CollapseOpenQuotes(%q) = %q, want %q", test.source, got, test.want)
		}
	}
}

// LuaMML writes a double quote in character data as &quot;; the document keeps the quote itself,
// which character data does not escape. A quote in an attribute value stays an entity.
func TestUnescapeTextQuotes(t *testing.T) {
	for _, test := range []struct{ source, want string }{
		{`<mtext>&quot;-&quot;</mtext>`, `<mtext>"-"</mtext>`},
		{`<mi>x</mi><mo>&quot;</mo><mi>y</mi>`, `<mi>x</mi><mo>"</mo><mi>y</mi>`},
		{`<mi data-value="a&quot;b">&quot;c&quot;</mi>`, `<mi data-value="a&quot;b">"c"</mi>`},
		{`<mo lspace="0.278em">≠</mo>`, `<mo lspace="0.278em">≠</mo>`},
		{`<mtext>&amp;quot;</mtext>`, `<mtext>&amp;quot;</mtext>`},
	} {
		if got := UnescapeTextQuotes(test.source); got != test.want {
			t.Errorf("UnescapeTextQuotes(%q) = %q, want %q", test.source, got, test.want)
		}
	}
}
