package authordir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathsLiveInTheAuthorsDirectory(t *testing.T) {
	if Dir != "relatex" {
		t.Fatalf("Dir = %q", Dir)
	}
	for _, path := range []string{Config, Hints, Alt, AltReview, Lint, Judge} {
		if filepath.Dir(path) != Dir {
			t.Errorf("%s is not in %s", path, Dir)
		}
	}
	if AltReview != Dir+"/"+AltReviewName || Lint != Dir+"/"+LintName {
		t.Error("saved review names do not name their files")
	}
}

func TestEnsureCreatesTheDirectory(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "a", "b")
	if err := Ensure(filepath.Join(directory, "file.json")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() || info.Mode().Perm() != 0o755 {
		t.Errorf("directory mode = %v", info.Mode())
	}
}

func TestEnsureReportsAFailedCreation(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parent, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(filepath.Join(parent, "child", "file.json")); err == nil {
		t.Fatal("Ensure created a directory under a file")
	}
}

func TestWriteFileLeavesOneCompleteFile(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "nested")
	path := filepath.Join(directory, "hints.json")
	if err := WriteFile(path, "relatex-*.tmp", []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, "relatex-*.tmp", []byte("second")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "second" {
		t.Errorf("contents = %q", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v", info.Mode())
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}

func TestWriteFileReportsAFailedWrite(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parent, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(filepath.Join(parent, "child", "hints.json"), "relatex-*.tmp", []byte("data")); err == nil {
		t.Fatal("WriteFile wrote under a file")
	}
}

func TestWriteFileReportsATemporaryFileItCannotName(t *testing.T) {
	directory := t.TempDir()
	if err := WriteFile(filepath.Join(directory, "hints.json"), "nested/relatex-*.tmp", []byte("data")); err == nil {
		t.Fatal("WriteFile accepted a pattern with a path separator")
	}
}

func TestWriteFileReportsAFileItCannotReplace(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "hints.json")
	if err := os.MkdirAll(filepath.Join(path, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, "relatex-*.tmp", []byte("data")); err == nil {
		t.Fatal("WriteFile replaced a non-empty directory")
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}
