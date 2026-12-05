package diagnostics

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestShippedProfileIncludesInputUnsafe(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	profile, loadErr := LoadProfile(root)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	codes := profile["codes"].(map[string]any)
	entry, ok := codes["input.unsafe"].(map[string]any)
	if !ok {
		t.Fatal("profiles/diagnostics.json is missing input.unsafe")
	}
	if entry["level"] != "fatal" {
		t.Fatalf("input.unsafe level = %v, want fatal", entry["level"])
	}
	if summary, _ := entry["summary"].(string); summary == "" {
		t.Fatal("input.unsafe summary is empty")
	}
}

func TestDiagnosticsLinesRejectsNonStringLevel(t *testing.T) {
	d := &Diagnostics{
		entries: []map[string]any{{"code": "bad.entry", "level": 123, "message": "malformed"}},
		orders:  [][]Place{nil},
	}
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("expected Lines to fail on non-string level")
		}
		failure, ok := recovered.(stagefail.Failure)
		if !ok || !strings.Contains(failure.Message, "expected a string") {
			t.Fatalf("unexpected panic: %#v", recovered)
		}
	}()
	_ = d.Lines("fatal")
}
