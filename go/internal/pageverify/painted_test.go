package pageverify

import "testing"

// The fonts of mathdesign call \epsilon, \varepsilon, \emptyset and the large delimiters by other names (papers5/1346); those of
// mathptmx paint \epsilon as the round letter and say so.
func TestGlyphsWithTheNamesOfOthers(t *testing.T) {
	for _, test := range []struct {
		text, font string
		place      int
		want       string
	}{
		{"ε", "mdbchri7m", 15, "ϵ"}, {"ϵ", "mdbchri7m", 34, "ε"}, {";", "mdbchr7y", 59, "∅"},
		{"¬", "mdbchr7v", 172, "\uFFFD"}, {"⏟", "mdbchr7v", 122, "⏟"},
		{";", "mdbchr7t", 59, ";"}, {"ε", "ptmri7y", 15, "ε"}, {"ε", "cmmi10", 34, "ε"}, {"φ", "mdbchri7m", 30, "ϕ"},
		{"d", "lcircle10", 100, "○"}, {"w", "lcirclew10", 119, "●"}, {"\x03", "lcircle10", 3, "\x03"},
	} {
		if got := painted(test.text, test.font, test.place); got != test.want {
			t.Errorf("%q of %s at %d: %q, want %q", test.text, test.font, test.place, got, test.want)
		}
	}
}
