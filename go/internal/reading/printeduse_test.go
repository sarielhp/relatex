package reading

import "testing"

// TestHyperrefLinkTextNamesTheNumberBareOrParenthesized: the book 0003 links equations with
// \hyperref[label]{Eq.~(\ref*{label})} ("Eq. (30.2)") and {(\ref*{label})} ("(30.2)"); a number
// glued to other text, a different number or a prefix of a longer one is still no use.
func TestHyperrefLinkTextNamesTheNumberBareOrParenthesized(t *testing.T) {
	for printed, want := range map[string]bool{
		"Lemma 2.1": true, "2.1": true, "Eq. (2.1)": true, "(2.1)": true,
		"Eq.(2.1)": false, "Eq. (2.10)": false, "(2.1) more": false, "Lemma 2.10": false, "Eq. 2.1)": false,
	} {
		if got := printedUse(`\hyperref`, printed, "2.1"); got != want {
			t.Errorf("%q: %v, want %v", printed, got, want)
		}
	}
	if printedUse(`\@firstoffive`, "(2.1)", "2.1") {
		t.Error(`\ref prints the number alone`)
	}
}

// TestHyperrefLinkTextWithoutANumberIsTheAuthorsName: \hyperref[label]{$c$-packed} prints a
// name, not the number: it links as printed, while an empty text or one printing another number
// does not.
func TestHyperrefLinkTextWithoutANumberIsTheAuthorsName(t *testing.T) {
	for printed, want := range map[string]bool{
		"-packed": true, "dense set": true, "(ii)": true, "c": true, "": false, "the 2 cases": false, "Step 3": false,
	} {
		if got := printedUse(`\hyperref`, printed, "2.1"); got != want {
			t.Errorf("%q: %v, want %v", printed, got, want)
		}
	}
	if printedUse(`\@firstoffive`, "dense", "2.1") {
		t.Error(`\ref prints the number, never a name`)
	}
}

// TestCleverefLinkTextIsTheNumberAfterItsTypeName: nameinlink puts "Theorem 3" or "eqs. (1)" in the
// link; the words carry no digit, and the number is a whole word.
func TestCleverefLinkTextIsTheNumberAfterItsTypeName(t *testing.T) {
	for printed, want := range map[string]bool{
		"3": true, "(3)": true, "Theorem 3": true, "eqs. (3)": true, "thm. 3": true,
		"Theorem 13": false, "Theorem 4": false, "Step 2 3": false, "Theorem(3)": false, "": false, " 3": false,
	} {
		if got := printedUse(`\cref`, printed, "3"); got != want {
			t.Errorf("%q: %v, want %v", printed, got, want)
		}
	}
}

// TestThinSpaceInReferenceNumberMatchesKernlessLabel: REVTeX subsection counters (V\,C, II\,B) keep
// U+2009 in text runs while label.printed.text drops kerns ("VC", "IIB"); ordinary ASCII spaces
// and mismatched letters still fail.
func TestThinSpaceInReferenceNumberMatchesKernlessLabel(t *testing.T) {
	for _, tc := range []struct {
		selector, raw, expected string
		foldMinus, want         bool
	}{
		{`\@firstoffive`, " V\u2009C", "VC", false, true},
		{`\@firstoffive`, " II\u2009B", "IIB", false, true},
		{`\@firstoffive`, " V\u2009C’", "VC'", false, true},
		{`\cref`, "Sec. V\u2009C", "VC", false, true},
		{`\cref`, "Sec.\u00A0V\u2009C", "VC", false, true},
		{`\hyperref`, "Theorem\u00A0V\u2009C", "VC", false, true},
		{`\hyperref`, "Theorem\u20093", "3", false, true},
		{`\@firstoffive`, " V C", "VC", false, false},
		{`\@firstoffive`, " V\u2009D", "VC", false, false},
		{`\@firstoffive`, "2\u2009–5", "2", false, false},
		{`\@firstoffive`, "A\u2009−1", "A-1", true, true},
		{`\@firstoffive`, "A\u2009−1", "A-1", false, false},
	} {
		printed := normalizePrinted(tc.raw, tc.foldMinus)
		if got := matchesPrintedUse(tc.selector, tc.raw, printed, tc.expected, tc.foldMinus); got != tc.want {
			t.Errorf("matchesPrintedUse(%q, %q, %q, foldMinus=%v) = %v, want %v",
				tc.selector, tc.raw, tc.expected, tc.foldMinus, got, tc.want)
		}
	}
}
