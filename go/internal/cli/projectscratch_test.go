package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// The harness puts a conversion's project cache in its run's scratch (decision 090).
func TestProjectScratchFollowsProjectsDirectory(t *testing.T) {
	input := filepath.Join(t.TempDir(), "paper.zip")
	if err := os.WriteFile(input, []byte("zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("RELATEX_PROJECTS_DIR", "")
	if got := projectScratch(input); filepath.Dir(got) != filepath.Join(os.Getenv("XDG_CACHE_HOME"), "relatex", "p") || len(filepath.Base(got)) != 8 {
		t.Fatalf("default project scratch %s", got)
	}
	runs := t.TempDir()
	t.Setenv("RELATEX_PROJECTS_DIR", runs)
	if got := projectScratch(input); filepath.Dir(got) != runs || len(filepath.Base(got)) != 8 {
		t.Fatalf("project scratch %s is not an 8-char hash under %s", got, runs)
	}
}
