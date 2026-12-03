package papersource

import (
	"github.com/sarielhp/relatex/internal/ojson"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
)

func TestRecordCompatibilityReportsGeneratedFontsDiagnostic(t *testing.T) {
	diags := diagnostics.New(map[string]any{
		"codes": map[string]any{
			"fonts.generated_metrics": map[string]any{"level": "whatever"},
		},
	}, nil, false)
	source := &Source{
		diagnostics: diags,
		report: ProbeReport{
			GeneratedFonts: []string{"larm1000", "larm1200"},
			Results:        map[string]StrategyResult{},
		},
	}
	source.recordCompatibility()
	entries := diags.Entries()
	if len(entries) != 1 {
		t.Fatalf("expected 1 diagnostic entry, got %v", entries)
	}
	entry := entries[0].(map[string]any)
	if ojson.ToS(entry["code"]) != "fonts.generated_metrics" || ojson.ToS(entry["level"]) != "whatever" {
		t.Fatalf("unexpected entry: %v", entry)
	}
}
