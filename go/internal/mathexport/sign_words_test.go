package mathexport

import "testing"

// TestNamedSign: a sign without a character is heard by the name the collector gives it, and as unreadable without one.
func TestNamedSign(t *testing.T) {
	const start = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>a</mi><mo`
	for attribute, want := range map[string]string{
		` intent="north-east-pitchfork"`: "north east pitchfork",
		"":                               "unreadable sign",
	} {
		root := ParsePaper(start + attribute + ">\ufffd</mo><mi>b</mi></math>")
		if got := AltText(root); got != "a["+want+"]b" && got != "a ["+want+"] b" {
			t.Errorf("AltText with%s = %q, want %q in brackets", attribute, got, want)
		}
		if got := (&speaker{}).token(root.Elements()[1]).text; got != want {
			t.Errorf("token with%s is heard %q, want %q", attribute, got, want)
		}
	}
}
