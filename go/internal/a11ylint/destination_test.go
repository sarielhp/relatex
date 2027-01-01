//go:build !windows

package a11ylint

import (
	"os"
	"path/filepath"
	"testing"
)

// A review copy replaces an earlier one. Reached through a link, the paper's own directory must not be taken for one,
// even when it holds a REVIEW.md that relatex wrote.
func TestAReviewCopyIsNeverWrittenOverThePaperThroughALink(t *testing.T) {
	root := t.TempDir()
	paper := filepath.Join(root, "work", "paper")
	if err := os.MkdirAll(paper, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"main.tex": "x", ReviewFile: reviewTitle + "\n"} {
		if err := os.WriteFile(filepath.Join(paper, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{"parent": filepath.Join(root, "work"), "direct": paper} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	for _, destination := range []string{filepath.Join(root, "parent", "paper"), filepath.Join(root, "parent"), filepath.Join(root, "direct")} {
		if prepareDestination(paper, destination) == nil {
			t.Errorf("%s is accepted", destination)
		}
		if _, err := os.Stat(filepath.Join(paper, "main.tex")); err != nil {
			t.Fatalf("%s: the paper is gone: %v", destination, err)
		}
	}
	if err := prepareDestination(paper, filepath.Join(root, "parent", "review", "copy")); err != nil {
		t.Errorf("a new directory behind a linked parent is refused: %v", err)
	}
}
