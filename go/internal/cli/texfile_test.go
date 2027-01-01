package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// `relatex paper.tex` converts the file's directory with that file as the main file; it was opened
// as a ZIP archive ("Truncated or missing ZIP end record").
func TestTexFileInputIsItsDirectoryAndMain(t *testing.T) {
	directory := t.TempDir()
	file := filepath.Join(directory, "quick_dog.tex")
	if err := os.WriteFile(file, []byte("\\documentclass{article}"), 0o600); err != nil {
		t.Fatal(err)
	}
	options := &convertOptions{}
	if got := texFileInput(file, options); got != directory {
		t.Fatalf("input = %q, want %q", got, directory)
	}
	if strVal(options.main) != "quick_dog.tex" {
		t.Fatalf("main = %v, want quick_dog.tex", options.main)
	}
}

// link/../main.tex is the file beside what link leads to; it took the main.tex beside link.
func TestTexFileInputFollowsALinkBeforeItsParent(t *testing.T) {
	directory := t.TempDir()
	folder := filepath.Join(directory, "real")
	if err := os.MkdirAll(filepath.Join(folder, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, place := range []string{directory, folder} {
		if err := os.WriteFile(filepath.Join(place, "main.tex"), []byte("\\documentclass{article}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(folder, "sub"), filepath.Join(directory, "link")); err != nil {
		t.Skip(err)
	}
	want, _ := filepath.EvalSymlinks(folder)
	if got := texFileInput(directory+"/link/../main.tex", &convertOptions{}); got != want {
		t.Errorf("input = %q, want %q", got, want)
	}
	if got := texFileInput(directory+"/real/../main.tex", &convertOptions{}); got != directory {
		t.Errorf("input = %q, want %q", got, directory)
	}
}

func TestTexFileInputKeepsDirectoriesAndArchives(t *testing.T) {
	directory := t.TempDir()
	archive := filepath.Join(directory, "paper.zip")
	if err := os.WriteFile(archive, []byte("PK"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{directory, archive} {
		options := &convertOptions{}
		if got := texFileInput(input, options); got != input || options.main != nil {
			t.Fatalf("%s changed to %q (main %v)", input, got, options.main)
		}
	}
}

func TestTexFileInputRefusesAnotherMain(t *testing.T) {
	directory := t.TempDir()
	file := filepath.Join(directory, "a.tex")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a different --main was accepted")
		}
	}()
	texFileInput(file, &convertOptions{main: new("b.tex")})
}
