package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
)

func TestNextStepHintGuidesAccessibilityWorkflow(t *testing.T) {
	product := t.TempDir()
	if err := os.MkdirAll(filepath.Join(product, "pdf-ua"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(product, "pdf-ua", "export.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	uncertified := ojson.Object{{"status", "succeeded"}, {"product", product}}
	if got := nextStepHint(uncertified, false); !strings.Contains(got, "relatex --accessible") {
		t.Fatalf("uncertified hint = %q, want --accessible guidance", got)
	}
	if err := os.WriteFile(filepath.Join(product, "accessibility.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := nextStepHint(uncertified, false); got != "" {
		t.Fatalf("certified without diagnostics hint = %q, want empty", got)
	}
	drafts := ojson.Object{
		{"status", "succeeded"},
		{"product", product},
		{"diagnostic_lines", []any{"paper.tex: warning[alt.unreviewed]: 3 figure descriptions are model drafts"}},
	}
	if got := nextStepHint(drafts, false); !strings.Contains(got, "relatex alt review") {
		t.Fatalf("drafts hint = %q, want alt review guidance", got)
	}
	failed := ojson.Object{{"status", "failed"}, {"product", product}}
	if got := nextStepHint(failed, false); got != "" {
		t.Fatalf("failed hint = %q, want empty", got)
	}
}
