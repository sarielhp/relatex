package frontpage

import "testing"

func TestAnAddressInsideALongerOneIsAnothers(t *testing.T) {
	const label = "ann@x.org"
	for text, want := range map[string]bool{"To: ann@x.org.": false, "(ann@x.org)": false, "To: joann@x.org": true, "jo.ann@x.org": true, label + ".uk": true,
		"see ...ann@x.org, or": false, "j!ann@x.org": true} {
		runes := []rune(text)
		start := runeIndex(runes, []rune(label), 0)
		if got := insideAddress(runes, start, start+len(label)); got != want {
			t.Errorf("%q: %t", text, got)
		}
	}
}
