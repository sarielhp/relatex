package paperdoc

import "testing"

// TestCaptionHeadReadsTheWholePrintedNumber holds every number form a caption prints: a plain number, a chapter
// part, several parts, an appendix letter and a supplementary letter with digits.
func TestCaptionHeadReadsTheWholePrintedNumber(t *testing.T) {
	cases := map[string]string{
		"Figure 3: A plot":        "Figure 3",
		"Figure 1.1: A plot":      "Figure 1.1",
		"Figure 2.3.4 Text":       "Figure 2.3.4",
		"Figure A.1: Appendix":    "Figure A.1",
		"Figure S3: Supplement":   "Figure S3",
		" TABLE IV  Results":      "TABLE IV",
		"Fig. 2. y":               "Fig. 2",
		"Table III.2: Two parts":  "Table III.2",
		"Algorithm 2 greedy step": "Algorithm 2",
	}
	for text, want := range cases {
		if got := CaptionHead(text); got != want {
			t.Errorf("CaptionHead(%q) = %q, want %q", text, got, want)
		}
	}
}

// TestCaptionHeadStopsAtTheNumber keeps the caption's text out of the head: text opening with a digit or a period
// after the number is the caption's own, and a number running on into a letter ("Figure 1a") is not a whole number
// to read.
// TestCaptionOpeningReadsAppendixAndSupplementaryNumbers holds what counts as a float's own caption opening:
// digits, Roman numerals and a letter or letters with digits (with a dot, a hyphen or nothing between), while a
// letter alone stays no number of a figure, as a panel's caption may begin with it.
func TestCaptionOpeningReadsAppendixAndSupplementaryNumbers(t *testing.T) {
	cases := map[string]bool{
		"Figure 2: A plot":           true,
		"Fig. 3. A plot":             true,
		"TABLE IV Results":           true,
		"Figure 1.1: A plot":         true,
		"Figure A.1: Appendix":       true,
		"Table B.2: Appendix":        true,
		"Figure S3: Supplement":      true,
		"Figure AB.12: Multi letter": true,
		"Figure A-1: Hyphen":         true,
		"Figure A1: No separator":    true,
		"Panel A":                    false,
		"Part B":                     false,
		"Figure A: Appendix letter":  false,
		"Figure 1a: A subcaption":    false,
		"Figure (a): A subcaption":   false,
		"Figure shows the plot":      false,
	}
	for text, want := range cases {
		if got := captionOpening.MatchString(text); got != want {
			t.Errorf("captionOpening(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestCaptionHeadStopsAtTheNumber(t *testing.T) {
	cases := map[string]string{
		"Figure 3. 4 experiments":   "Figure 3",
		"Figure 1.1. 2 shows":       "Figure 1.1",
		"Figure 3 4 experiments":    "Figure 3",
		"Figure 2: 1998 results":    "Figure 2",
		"Figure 1a: A subcaption":   "",
		"Figure 1.1a: A subfigure":  "",
		"Figure 1.1: 2.1 shows":     "Figure 1.1",
		"Figure 1.1.2.3.4: Parts":   "Figure 1.1.2.3.4",
		"Figure (a): A subcaption":  "",
		"Figure A: Appendix letter": "Figure A",
		"Figure shows the plot":     "",
	}
	for text, want := range cases {
		if got := CaptionHead(text); got != want {
			t.Errorf("CaptionHead(%q) = %q, want %q", text, got, want)
		}
	}
}
