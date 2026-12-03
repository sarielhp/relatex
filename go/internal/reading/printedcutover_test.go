package reading

import "testing"

func observedLabel(number, text string) *LabelRecord {
	return &LabelRecord{Name: "l", Number: number, Printed: &PrintedValue{Text: text, Observed: true}}
}

// A label whose printed number was observed prints it: the legacy reading's flat math tag and the
// printed text agree, and a number the legacy reading could not read is the printed one now.
func TestPrintedLabelNumberPrefersTheObservedNumber(t *testing.T) {
	for name, label := range map[string]*LabelRecord{
		"math tag":      observedLabel(`{$P_{\tau }$}`, "Pτ"),
		"unread source": observedLabel(`{\bfseries\Alph{section}.1}`, "A.1"),
		"macro tag":     observedLabel(`{$P_{M\times \R }$}`, "PM×R"),
	} {
		got := printedLabelNumber(label)
		want := label.Printed.Text
		if got != want {
			t.Errorf("%s: printedLabelNumber = %q, want %q", name, got, want)
		}
	}
	if legacyLabelNumber(observedLabel(`{\bfseries\Alph{section}.1}`, "A.1")) != `{\bfseries\Alph{section}.1}` {
		t.Error("the legacy reading was expected to give up on the macro source")
	}
}

// Unobserved, or a stream without printed-0.1: the legacy reading, unchanged.
func TestPrintedLabelNumberFallsBackToTheLegacyReading(t *testing.T) {
	for name, label := range map[string]*LabelRecord{
		"no field":    {Number: `{$\dagger $}`},
		"unobserved":  {Number: `{$\dagger $}`, Printed: &PrintedValue{Unobserved: "undecoded glyphs"}},
		"empty print": {Number: `{$\dagger $}`, Printed: &PrintedValue{Text: "", Observed: false}},
	} {
		if got := printedLabelNumber(label); got != "†" {
			t.Errorf("%s: printedLabelNumber = %q, want the legacy †", name, got)
		}
	}
}

// The report gives an observed target its printed number and no printed field; an unobserved
// target keeps the recorded one.
func TestShownTargetsGiveTheObservedNumber(t *testing.T) {
	targets := []*Target{
		{Label: "a", Number: `{$P_{\tau }$}`, Printed: &PrintedValue{Text: "Pτ", Observed: true}},
		{Label: "b", Number: "3.2"},
	}
	shown := shownTargets(targets)
	if shown[0].Number != "Pτ" || shown[0].Printed != nil {
		t.Errorf("observed target %+v (the report has no printed field)", shown[0])
	}
	if shown[1].Number != "3.2" || targets[0].Number != `{$P_{\tau }$}` {
		t.Errorf("unobserved target %+v, input changed %+v", shown[1], targets[0])
	}
}

// The text a use prints is the observed number for a target made from an observed label, the legacy
// reading of the recorded number otherwise.
func TestLabelPrintsPrefersTheObservedNumberOfATarget(t *testing.T) {
	e := &Evidence{}
	observed := &Target{Label: "l", Number: `{\bfseries\Alph{section}.1}`,
		Printed: &PrintedValue{Text: "A.1", Observed: true}}
	if got := e.labelPrints(observed); got == nil || *got != "A.1" {
		t.Errorf("labelPrints = %v, want A.1", got)
	}
	if got := e.labelPrints(&Target{Label: "l", Number: "3.1"}); got == nil || *got != "3.1" {
		t.Errorf("legacy labelPrints = %v, want 3.1", got)
	}
	if got := e.labelPrints(&Target{Label: "l", Number: `{\bfseries\Alph{section}.1}`}); got != nil {
		t.Errorf("an unread number vouches for no text, got %q", *got)
	}
}
