// suite: unit
package html

import "testing"

func TestOneSpaceAfterAFormulaThatEndsInOne(t *testing.T) {
	formula := func(end string) string {
		return "<span data-kind=\"math\"><math><semantics><mrow><mn>4</mn>" + end + "</mrow><annotation>4</annotation></semantics></math></span>"
	}
	for _, test := range []struct {
		name, end string
		beside    bool
		want      string
	}{
		{"thin space", "<mspace width='0.167em'/>", true, "margin-inline-end:-0.167em"},
		{"a quad leaves the quad", "<mspace width='1em'/>", true, "margin-inline-end:-0.333em"},
		{"unbreakable space", "<mtext>\u00a0</mtext>", true, "margin-inline-end:-0.333em"},
		{"points", "<mspace width='3pt'/>", true, "margin-inline-end:-0.250em"},
		{"no space in the text", "<mspace width='0.167em'/>", false, ""},
		{"no space in the formula", "", true, ""},
		{"space taken back", "<mspace width='-0.167em'/>", true, ""},
	} {
		paper := &Paper{spaceBeside: test.beside}
		if got := paper.withoutSecondSpace(formula(test.end)); got != test.want {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}
