package reading

import (
	"errors"
	"testing"

	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestRetainedReadingRequiresCollectorHeader(t *testing.T) {
	input := &StreamInput{Header: StreamHeader{Protocol: "0.3", Retained: true}}
	observed, err := New(input, nil, nil, Areas{})
	if err != nil {
		t.Fatal(err)
	}
	report, err := observed.Retain(&MathRetention{Status: "verified"}).Report()
	if report != nil || err == nil || err.Error() != "missing collector header for retained reading" {
		t.Fatalf("Report() = %v, %v, want missing collector header error", report, err)
	}

	input.Header.Notes01 = true
	observed, err = New(input, nil, nil, Areas{Notes: notes.NewTyped})
	if observed != nil || err == nil || err.Error() != "missing collector header for notes" {
		t.Fatalf("New() with notes = %v, %v, want missing collector header error", observed, err)
	}
}

func TestNoteStructureRefusesMissingContextEntity(t *testing.T) {
	input, err := DecodeStream([]map[string]any{
		{"kind": "header", "protocol": "0.6", "adapter": "bridge"},
		{"kind": "context", "parent": int64(0), "role": "paragraph"},
	})
	requireReadingSuccess(t, err)
	// The structure projection must carry its own lookup failure.
	input.Contexts = nil
	observed := &Evidence{input: input, notes: &readingNotes{}}
	want := stagefail.Failure{Message: `key not found: "entity"`, Lookup: true}
	if err := observed.readStructure(); !errors.Is(err, want) {
		t.Fatalf("readStructure() = %v, want %v", err, want)
	}
}
