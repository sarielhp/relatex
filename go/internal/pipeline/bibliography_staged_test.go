package pipeline

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStagedBstInputs(t *testing.T) {
	t.Run("without staged directory", func(t *testing.T) {
		dir := t.TempDir()
		if got := stagedBstInputs(dir, "/x"); got != "/x" {
			t.Fatalf("stagedBstInputs(%q, %q) = %q, want %q", dir, "/x", got, "/x")
		}
	})
	t.Run("with staged directory", func(t *testing.T) {
		dir := t.TempDir()
		want := filepath.Join(dir, "bibstyle")
		if err := os.Mkdir(want, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := stagedBstInputs(dir, "/x"); got != want {
			t.Fatalf("stagedBstInputs(%q, %q) = %q, want %q", dir, "/x", got, want)
		}
	})
	t.Run("empty given without staged directory", func(t *testing.T) {
		dir := t.TempDir()
		if got := stagedBstInputs(dir, ""); got != "" {
			t.Fatalf("stagedBstInputs(%q, %q) = %q, want %q", dir, "", got, "")
		}
	})
}

func TestStageBibliographyStyleWithoutHostStagesNothing(t *testing.T) {
	if deps := (&conversion{}).stageBibliographyStyle(); deps != nil {
		t.Fatalf("stageBibliographyStyle() = %#v, want nil", deps)
	}
}
