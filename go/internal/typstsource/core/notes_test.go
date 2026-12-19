package core

import (
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/numbering"
)

// Note numbering plans, labels and counts per pass; descriptions swap per block and skip repeats; the abstract flag
// holds what it was told.
func TestNoteNumbersDescriptionsAndAbstract(t *testing.T) {
	notes := &NoteNumbers{}
	notes.Reset()
	notes.Plan("n1", numbering.SeriesDirective{})
	if _, ok := notes.Directive("n1"); !ok || notes.Series() == nil {
		t.Fatal("planned directive or series missing")
	}
	notes.SetLabel("n1", "fn-1")
	if label, ok := notes.Label("n1"); !ok || label != "fn-1" || notes.LabelCount() != 1 {
		t.Fatal("label wrong")
	}
	notes.Reset()
	if _, ok := notes.Label("n1"); ok || notes.LabelCount() != 0 {
		t.Fatal("Reset kept a label")
	}
	descriptions := &Descriptions{}
	descriptions.Add("a")
	outer := descriptions.Swap(nil)
	descriptions.Add("b")
	descriptions.Add("b")
	if inner := descriptions.All(); len(inner) != 1 || len(outer) != 1 {
		t.Fatalf("inner %v outer %v", inner, outer)
	}
	descriptions.Swap(outer)
	if all := descriptions.All(); len(all) != 1 || all[0] != "a" {
		t.Fatalf("restored %v", all)
	}
	abstract := &AbstractState{}
	abstract.SetOpen(true)
	if !abstract.Open() {
		t.Fatal("abstract not open")
	}
}
