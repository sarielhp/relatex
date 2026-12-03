package pdftag

import "testing"

// A spacing cedilla after its letter in the model's text (papers6/1147, "Hazırbas¸") is the letter the page
// paints; a spacing accent after no letter, and plain text, stay as they are.
func TestComposeSpacingAccents(t *testing.T) {
	cases := map[string]string{
		"Hazırbas¸":  "Hazırbaş",
		"plain text": "plain text",
		"¸ alone":    "¸ alone",
		"1¸":         "1¸",
	}
	for in, want := range cases {
		if got := composeSpacingAccents(in); got != want {
			t.Errorf("composeSpacingAccents(%+q) = %+q, want %+q", in, got, want)
		}
	}
}
