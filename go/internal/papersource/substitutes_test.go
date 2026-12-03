package papersource

import (
	"github.com/sarielhp/relatex/internal/ojson"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
)

func TestRecordCompatibilityReportsSubstitutesAndIpeGraphics(t *testing.T) {
	diags := diagnostics.New(map[string]any{
		"codes": map[string]any{
			"source.package_substituted": map[string]any{"level": "warning"},
			"figure.ipe_converted":       map[string]any{"level": "warning"},
			"figure.ipe_placeholder":     map[string]any{"level": "alert"},
		},
	}, nil, false)
	source := &Source{
		diagnostics: diags,
		report: ProbeReport{
			Compatibility: []CompatibilityEntry{{Shim: "psfig", Cause: "missing"}},
			IpeGraphics:   []IpeGraphic{{Path: "a.ipe", How: "EPS"}, {Path: "b.ipe", How: "placeholder"}},
			Results:       map[string]StrategyResult{},
		},
	}
	source.recordCompatibility()
	codes := []string{}
	for _, entry := range diags.Entries() {
		codes = append(codes, ojson.ToS(entry.(map[string]any)["code"])+"/"+ojson.ToS(entry.(map[string]any)["level"]))
	}
	want := []string{"source.package_substituted/warning", "figure.ipe_converted/warning", "figure.ipe_placeholder/alert"}
	if !slices.Equal(codes, want) {
		t.Errorf("codes = %v, want %v", codes, want)
	}
}
