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
