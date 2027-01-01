package html

import "testing"

func TestReferenceNamesKindWords(t *testing.T) {
	rows := []struct {
		target, text, previous, want string
	}{
		{"figure", "2", "Algorithm ", ""},
		{"figure", "2", "Algorithms ", ""},
		{"figure", "2", "Alg. ", ""},
		{"figure", "2", "Listing ", ""},
		{"figure", "2", "Listings ", ""},
		{"math", "16", "Line ", ""},
		{"math", "16", "Lines ", ""},
		{"figure", "2", "Exercise ", ""},
		{"figure", "2", "Exercises ", ""},
		{"figure", "2", "see ", "Figure 2"},
		{"figure", "2", "Fig. ", ""},
		{"math", "16", "the Online ", "Equation 16"},
		{"figure", "2", "the Algorithmic ", "Figure 2"},
	}
	for _, row := range rows {
		got := referencePaper("en").referenceName(testSpan(referenceSpan(row.text, row.target)), row.previous)
		if got != row.want {
			t.Errorf("%s %q after %q: got %q, want %q", row.target, row.text, row.previous, got, row.want)
		}
	}
}
