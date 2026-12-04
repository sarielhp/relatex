package mathml

import "testing"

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
