package reading

import "testing"

// An appendix section's label (hyperref anchor appendix.A, no counter: papers4/1072) is a section label,
// and its letter names the heading that prints it, not one that merely starts with that letter.
func TestAppendixLabelIsASectionLabelPrintingItsLetter(t *testing.T) {
	label := &LabelRecord{Name: "app:bin", Counter: "", Anchor: "appendix.A", Number: "A"}
	if got := sectionCounterOf(label); got != "section" {
		t.Fatalf("sectionCounterOf(appendix.A) = %q, want section", got)
	}
	cases := map[string]bool{
		" A. BINNING OF STELLAR PARTICLES": true,
		"A BINNING":                        true,
		" ACKNOWLEDGMENTS":                 false,
		"AUTHOR CONTRIBUTIONS":             false,
	}
	for text, want := range cases {
		if got := printedNumber(text, "A"); got != want {
			t.Errorf("printedNumber(%q, A) = %v, want %v", text, got, want)
		}
	}
	if !printedNumber("3. Title", "3") || printedNumber("3.1 Title", "3") {
		t.Fatalf("numeric section numbers changed")
	}
}
