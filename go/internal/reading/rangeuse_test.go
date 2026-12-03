package reading

import "testing"

// TestHyperrefRangeTextLinksItsFirstEnd: \linesref is \hyperref[a]{Lines~\ref*{a}--\ref*{b}}: the
// link names the first label, whose number closes the words before the dash (arXiv hunt 2012.06959);
// a range starting at another number, or one with no end number, is no use.
func TestHyperrefRangeTextLinksItsFirstEnd(t *testing.T) {
	for printed, want := range map[string]bool{
		"Lines 2–5": true, "2-5": true, "Lines 2--5": true, "Lines (2)–(5)": true,
		"Lines 3–5": false, "Lines 12–2": false, "Lines 2–": false, "Lines 2–end": false,
	} {
		if got := printedUse(`\hyperref`, printed, "2"); got != want {
			t.Errorf("%q: %v, want %v", printed, got, want)
		}
	}
	if printedUse(`\@firstoffive`, "2–5", "2") {
		t.Error(`\ref prints the number alone`)
	}
}
