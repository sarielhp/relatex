package pdfua

import (
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
)

func TestDiagnosticsRoundTripThroughTheReport(t *testing.T) {
	found := []Diagnostic{{"pdfua.invalid", "veraPDF rejects the tagged PDF", 3}, {"pdfua.unverified", "not validated", 0}}
	report := ojson.Object{{"diagnostics", DiagnosticList(found)}}
	if got := Diagnostics(report); !reflect.DeepEqual(got, found) {
		t.Errorf("Diagnostics = %v, want %v", got, found)
	}
	if got := Diagnostics(ojson.Object{}); len(got) != 0 {
		t.Errorf("Diagnostics of a report without findings = %v", got)
	}
}
