package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// ifacconf's \address[First] and \thanks[footnoteinfo] set labels on marks the class prints ("*",
// a star), not on numbered elements (arXiv hunt 1703.04901): they name no block, and the uses that
// print the mark are neither reported nor linked. A footnote label with the footnote's own count,
// or any other label with no mark, still names its element.
func TestFrontMatterMarkLabelsAreNeitherReportedNorLinked(t *testing.T) {
	for _, test := range []struct {
		anchor, number string
		want           bool
	}{
		{"address.1", "*", true}, {"address.2", "**", true}, {"footnote.1", `\hbox {$\star $}\relax`, true},
		{"footnote.1", "⋆", true}, {"footnote.3", "3", false}, {"footnote.1", "", false},
		{"section.2", "2", false}, {"equation.1", "1", false},
	} {
		label := &LabelRecord{Name: "x", Anchor: test.anchor, Number: test.number}
		if got := frontMatterMark(label); got != test.want {
			t.Errorf("%s %q: %v, want %v", test.anchor, test.number, got, test.want)
		}
	}
	e := &Evidence{}
	requireReadingSuccess(t, e.resolveLabel("First", &LabelRecord{Name: "First", Anchor: "address.1", Number: "*"}))
	if len(e.diagnostics) != 0 || len(e.targets) != 0 || !e.marks["First"] {
		t.Fatalf("mark label: diagnostics %v targets %v marks %v", e.diagnostics, e.targets, e.marks)
	}
	// A mark whose printed text TeX recorded is declared with it, never reported as a lost owner.
	printed := &Evidence{}
	requireReadingSuccess(t, printed.resolveLabel("label1", &LabelRecord{Name: "label1", Anchor: "address.1", Number: "a", TargetEntity: int64(0),
		Printed: &PrintedValue{Text: "a", Observed: true}}))
	if len(printed.diagnostics) != 1 || printed.diagnostics[0].Marker != "a" || !printed.diagnostics[0].FrontMark {
		t.Fatalf("observed mark: diagnostics %v", printed.diagnostics)
	}
	span := &Span{Type: "reference", ID: "r1", Reference: int64(1), Target: "First", Text: "*", HasText: true}
	e.references = omap.New[any, *ReferenceRecord]()
	e.references.Set(int64(1), &ReferenceRecord{Target: "First", Selector: `\@firstoffive`})
	e.resolveReference(map[any]*Target{}, span, false)
	if len(e.diagnostics) != 0 || !unlinked(span) {
		t.Fatalf("use of a mark: diagnostics %v, linked %v", e.diagnostics, !unlinked(span))
	}
	span.Target = "Other"
	e.resolveReference(map[any]*Target{}, span, false)
	if len(e.diagnostics) != 1 {
		t.Fatalf("a use of an unknown label must be reported, got %v", e.diagnostics)
	}
}

// A \label after a bare \refstepcounter{equation} is declared with its printed number; one anchored elsewhere is not.
func TestSteppedEquationLabelIsDeclaredWithItsPrintedNumber(t *testing.T) {
	label := &LabelRecord{Name: "x", Anchor: "equation.1", Counter: "equation", Number: "1",
		TargetEntity: int64(0), Printed: &PrintedValue{Text: "1", Observed: true}}
	if row := markerDiagnostic("x", label); !row.HasMarker || row.Marker != "1" || row.FrontMark {
		t.Fatalf("stepped equation label: %+v", row)
	}
	if steppedEquationLabel(&LabelRecord{Counter: "equation", Anchor: "other"}) {
		t.Fatal("an equation label anchored elsewhere is not stepped")
	}
}

// beamer anchors each label at its own name: a label on a user counter (slides/0005's
// \refstepcounter{myexample}\label{Eg:9-1} in a user environment, no element) is declared with its printed
// number as other user-counter labels are; a label anchored at another name, or on a standard counter, is not.
func TestBeamerUserCounterLabelIsDeclaredWithItsPrintedNumber(t *testing.T) {
	for _, test := range []struct {
		counter, anchor string
		want            bool
	}{
		{"myexample", "Eg:9-1", true}, {"myexample", "myexample.1", true}, {"myexample", "other", false},
		{"section", "Eg:9-1", false}, {"", "Eg:9-1", false},
	} {
		label := &LabelRecord{Name: "Eg:9-1", Anchor: test.anchor, Counter: test.counter}
		if got := customCounterLabel(label); got != test.want {
			t.Errorf("%s %s: %v, want %v", test.counter, test.anchor, got, test.want)
		}
	}
	row := markerDiagnostic("Eg:9-1", &LabelRecord{Name: "Eg:9-1", Anchor: "Eg:9-1", Counter: "myexample", Number: "1",
		TargetEntity: int64(0), Printed: &PrintedValue{Text: "1", Observed: true}})
	if row.Marker != "1" || row.FrontMark {
		t.Fatalf("beamer user-counter label: %+v", row)
	}
}
