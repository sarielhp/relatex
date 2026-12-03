package notes

import (
	"testing"

	"github.com/sarielhp/relatex/internal/evidence"
)

func printedVal(text string) *evidence.Printed {
	return &evidence.Printed{Text: text, Scripts: "^"}
}

// An observed mark is the one read, over the recorded number's legacy reading.
func TestMarkReadingPrefersTheObservedMark(t *testing.T) {
	got := markReading(printedVal("⋆"), "3")
	if got == nil || *got != "⋆" {
		t.Errorf("markReading with printed = %v, want ⋆", got)
	}
}

// A mark the legacy reading gives up on (code the PDF shows as text) gets its printed text.
func TestMarkReadingSuppliesWhatTheLegacyReadingGaveUpOn(t *testing.T) {
	number := `\@fnsymbol\c@footnote`
	if expectedMark(number) != nil {
		t.Fatal("the legacy reading was expected to give up")
	}
	if got := markReading(printedVal("†"), number); got == nil || *got != "†" {
		t.Errorf("markReading = %v, want †", got)
	}
}

// Unobserved, or a stream without printed-0.1: the legacy reading, unchanged.
func TestMarkReadingFallsBackWhenUnobserved(t *testing.T) {
	got := markReading(nil, " 4 ")
	if got == nil || *got != "4" {
		t.Errorf("markReading = %v, want the legacy 4", got)
	}
	if got := markReading(nil, `\@thefnmark `); got != nil {
		t.Errorf("an unreadable number prints nothing, got %q", *got)
	}
}

// An observed empty mark box is an observed "prints nothing": no text equals it.
func TestMarkReadingObservedEmptyPrintsNothing(t *testing.T) {
	if got := markReading(printedVal(""), "3"); got != nil {
		t.Errorf("markReading = %q, want nil", *got)
	}
}

// A retained note reports the mark its body printed; scripts do not change the text.
func TestShownNumberPrefersTheBodysPrintedMark(t *testing.T) {
	if got := shownNumber(printedVal("a"), `\@thefnmark `); got != "a" {
		t.Errorf("shownNumber = %q, want a", got)
	}
	if got := shownNumber(nil, `\protect \mbox {{$\protect \mbox {${^{\star }}$}\relax $}}`); got != "⋆" {
		t.Errorf("legacy shownNumber = %q, want ⋆", got)
	}
}
