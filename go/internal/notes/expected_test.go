package notes

import (
	"testing"

	"github.com/sarielhp/relatex/internal/evidence"
)

func TestProvenanceKeysSetTheObservationsAside(t *testing.T) {
	record := noteStream()[4]
	record["title"] = true
	if !hasProvenanceKeys(record, "note_body") {
		t.Error("title and printed observations are allowed")
	}
	record["title"] = false
	if hasProvenanceKeys(record, "note_body") {
		t.Error("a false title is an extra field")
	}
	delete(record, "title")
	for foot, allowed := range map[any]bool{int64(1): true, int64(0): false, "1": false} {
		record["foot"] = foot
		if hasProvenanceKeys(record, "note_body") != allowed {
			t.Errorf("the foot %v of a minipage: allowed = %v", foot, !allowed)
		}
	}
	delete(record, "foot")
	if !validPrinted(record) || !validPrinted(map[string]any{"number": "1"}) || validPrinted(map[string]any{"printed": "1"}) {
		t.Error("printed must be an object when present")
	}
}

func TestExpectedMarkReadsWrappedSymbols(t *testing.T) {
	got := expectedMark(`\hbox {$\star $}\relax `)
	if got == nil || *got != "⋆" {
		t.Fatalf("a boxed star prints ⋆: %v", got)
	}
	if !evidence.SameMark("⋆", got) || evidence.SameMark("†", got) {
		t.Errorf("the printed star matches, a different mark must differ")
	}
	if got := expectedMark(`\@thefnmark`); got != nil {
		t.Errorf("code that prints nothing has no expected mark: %v", *got)
	}
	if got := expectedMark("3"); got == nil || *got != "3" {
		t.Errorf("a literal stays: %v", got)
	}
}
