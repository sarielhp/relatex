package markup

import "testing"

// A display's tag text: parenthesised as recorded, or bare only when a math span carries it
// (\tag*{$\dagger$}); a lone word or digit in prose is no tag.
func TestTagTextShapes(t *testing.T) {
	for text, want := range map[string]bool{
		"(P)": true, "(4NLS)": true, "(12a)": true,
		"†": true, "‡‡": true, "4NLS": true,
		"and": false, "12": false, "": false, "x + y": false, "(x": false,
	} {
		if got := TagPattern.MatchString(text) || BareTagText(text); got != want {
			t.Errorf("isTagText(%q) = %v, want %v", text, got, want)
		}
	}
}
