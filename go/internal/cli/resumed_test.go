package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestResumedKeysDropAcceptanceAndKeepSplit(t *testing.T) {
	for _, stale := range []string{"verification_profile", "authored_proof", "frozen_pdf"} {
		if slices.Contains(resumedKeys, stale) {
			t.Fatalf("resumedKeys still contains %q", stale)
		}
	}
	if !slices.Contains(resumedKeys, "split") {
		t.Fatal("resumedKeys is missing split")
	}

	attempt := t.TempDir()
	runJSON := `{"configuration":{"formats":["html"],"split":"none","verification_profile":"draw12","authored_proof":"/tmp/p","frozen_pdf":"/tmp/f.pdf"},"main":"paper.tex"}`
	if err := os.WriteFile(filepath.Join(attempt, "run.json"), []byte(runJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	options := &convertOptions{cache: new("auto")}
	resumedSettings(attempt, options)
	if got := conversionOptions(repositoryRoot(t), options, t.TempDir(), t.TempDir(), t.TempDir(), nil); got.Split != "none" {
		t.Fatalf("Split = %q, want none", got.Split)
	}
}
