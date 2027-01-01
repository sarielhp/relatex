package mathexport

import (
	"strings"
	"testing"
)

// A sign without a Unicode character is named in the text alternative and has no words: a reader never meets U+FFFD.
func TestUnreadableSignsAreNamed(t *testing.T) {
	cases := map[string]string{
		"<mi>M</mi><mo>=</mo><mi>\ufffd</mi>":                                        "M = [unreadable sign]",
		"<mi>a</mi><mo>=</mo><munder><mi>b</mi><mo>\ufffd\ufffd\ufffd</mo></munder>": "a = b_[unreadable sign]",
	}
	for body, want := range cases {
		tree := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + body + "</math>")
		if got := AltText(tree); got != want {
			t.Errorf("%s: %q, want %q", body, got, want)
		}
		if words := Spoken(tree); strings.Contains(words, "\ufffd") || !strings.Contains(words, unreadableSign) {
			t.Errorf("%s: spoken as %q", body, words)
		}
		if words, said := SpokenName(tree, "", nil, nil, PaperLetters{}); said {
			t.Errorf("%s: has the words %q", body, words)
		}
	}
}
