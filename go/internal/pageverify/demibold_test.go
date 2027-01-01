package pageverify

import "testing"

// LaTeX's bold of Latin Modern is LMRomanDemi10 at the sizes that have it (papers4/0865: 127 letters).
func TestDemiIsBold(t *testing.T) {
	for font, want := range map[string]bool{"LMRomanDemi10-Regular": true, "LMRomanDemi10-Oblique": true, "LMRoman10-Regular": false} {
		if got := boldFonts.MatchString(font); got != want {
			t.Errorf("%s is bold: %v", font, got)
		}
	}
}
