//go:build unix

package pipeline

import (
	"path/filepath"
	"syscall"
	"testing"
)

// A pipe is no file to read: opening it would wait for a writer for ever.
func TestAPipeInTheOutputIsNotRead(t *testing.T) {
	paper := t.TempDir()
	putFile(t, paper, "typst/main.typ", "x")
	if err := syscall.Mkfifo(filepath.Join(paper, "typst/main.pdf"), 0o644); err != nil {
		t.Skip(err)
	}
	record := ownership{"typst": {"main.typ": {digestOf(filepath.Join(paper, "typst/main.typ"))}}}
	if record.look(paper, "typst").whole() {
		t.Error("the pipe is taken for relatex's")
	}
}
