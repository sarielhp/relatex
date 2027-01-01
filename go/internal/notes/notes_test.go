package notes

import "testing"

func TestBlankMark(t *testing.T) {
	cases := map[string]bool{"": true, `\@thefnmark`: true, ` \relax `: true, `\protect $\relax $`: true,
		`{}`: true, `\relaxed`: false, `1`: false, `\protect\dagger`: false, `$*$`: false,
		`\thefootnote`: true, `\hskip -12pt`: true, `\hskip -12.1pt`: true, `\hskip 3pt 1`: false, `\hskipx`: false, `\hbox {}`: true, `\null`: true, `\mbox{\dag}`: false,
		`\protect \ensuremath { }`: true, `\ensuremath{\star}`: false}
	for number, want := range cases {
		if got := blankMark(number); got != want {
			t.Errorf("blankMark(%q) = %v, want %v", number, got, want)
		}
	}
}

func TestMathMLText(t *testing.T) {
	mathml := `<?xml version="1.0"?><math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>x</mi>` +
		`<mo>&#x2217;</mo></msup><!-- c --><mtext><![CDATA[a b]]>&amp;</mtext></math>`
	if got := RemoveSpace(MathMLText(mathml)); got != "x∗ab&" {
		t.Errorf("MathMLText = %q", got)
	}
	if got := RemoveSpace("a\u00a0b\u2028c\td"); got != "abcd" {
		t.Errorf("RemoveSpace = %q", got)
	}
}

// A note reports its printed mark: raw TeX resolves, plain numbers stay as recorded.
func TestPrintNumber(t *testing.T) {
	cases := map[string]string{`\protect \mbox {{$\protect \mbox {${^{\star }}$}\relax $}}`: "⋆", "3": "3", `\@thefnmark `: ""}
	for number, want := range cases {
		v := &view{number: number, hasNumber: true}
		if printNumber(v); v.number != want {
			t.Errorf("printNumber(%q) = %v, want %q", number, v.number, want)
		}
	}
	v := &view{}
	if printNumber(v); v.hasNumber || v.number != "" {
		t.Errorf("a note without a number gained one: %+v", v)
	}
}
