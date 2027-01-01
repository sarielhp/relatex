package html

import "testing"

func TestReferenceNameFirstWordKindRegression(t *testing.T) {
	language := "en"
	previous := ""
	tests := []struct {
		name   string
		text   string
		target string
		want   string
	}{
		{"figure text to section", "Figure 1.1", "head", ""},
		{"equation abbreviation", "Eq. (6.2)", "math", ""},
		{"lemma text", "Lemma 6.6.6", "thp", ""},
		{"step is not a kind word", "Step 1", "item", "Item Step 1"},
		{"plain number", "2", "head", "Section 2"},
		{"figure abbreviation", "Fig. 3", "figure", ""},
		{"whole word only", "Figurative 2", "head", "Section Figurative 2"},
		{"kind later in sentence", "see Lemma 2", "thp", ""},
		{"parenthesized lemma", "(Lemma 2)", "thp", ""},
		{"parenthesized figure abbreviation", "(Fig. 4)", "head", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := referencePaper(language).referenceName(testSpan(referenceSpan(tt.text, tt.target)), previous)
			if got != tt.want {
				t.Errorf("referenceName(%q, %q) = %q, want %q", tt.text, tt.target, got, tt.want)
			}
		})
	}
}
