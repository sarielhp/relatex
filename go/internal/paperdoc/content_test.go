package paperdoc

import "testing"

// The span text builder (content.go) maps the collector's markers and the shaped Arabic glyphs:
// the unmapped marker prints as U+FFFD, the painted-rule marker disappears, and a presentation
// form keeps the letter it shows.
func TestNormalizedTextKeepsTheShownLetters(t *testing.T) {
	for _, test := range []struct{ in, want string }{
		{"a[unmapped]b", "a\ufffdb"},
		{"a[rule]b", "ab"},
		{"x\uFE70y", "x \u064By"},
		{"plain", "plain"},
	} {
		if got := normalizedText(test.in); got != test.want {
			t.Fatalf("normalizedText(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}
