package paperdoc

import "testing"

func TestTheoremHeadReadsTitleNumberNoteAndPunctuation(t *testing.T) {
	cases := []struct{ text, title, want string }{
		{"Theorem 2.1 (Key). Every graph", "Theorem", "Theorem 2.1 (Key)."},
		{"LEMMA 3. Let x", "Lemma", "LEMMA 3."},
		{"Remark. Note that", "Remark", "Remark."},
		{"2.1 Theorem. Swapped", "Theorem", ""},
		{"Claim 1. Unnamed", "", ""},
	}
	for _, c := range cases {
		if got := TheoremHead(c.text, c.title); got != c.want {
			t.Errorf("TheoremHead(%q, %q) = %q, want %q", c.text, c.title, got, c.want)
		}
	}
}
