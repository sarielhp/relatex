package fontmodel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func linkedFont(t *testing.T, content string) (map[string]any, string) {
	t.Helper()
	source := filepath.Join(t.TempDir(), "face.otf")
	if err := os.WriteFile(source, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	file := map[string]any{"name": "0123456789abcdef-face.otf", "sha256": command.FileDigest(source), "source": source}
	return map[string]any{"fonts": map[string]any{"items": []any{map[string]any{"file": file}, map[string]any{"file": file}, map[string]any{}}}}, source
}

func TestWriteFilesCopiesEachLinkedFontOnceBesideThePage(t *testing.T) {
	document, _ := linkedFont(t, "font bytes")
	directory := t.TempDir()
	if err := WriteFiles(document, directory); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "fonts", "0123456789abcdef-face.otf"))
	if err != nil || string(data) != "font bytes" {
		t.Errorf("font file = %q, %v", data, err)
	}
}

func TestWriteFilesWritesNothingWithoutLinkedFonts(t *testing.T) {
	directory := t.TempDir()
	if err := WriteFiles(map[string]any{"fonts": map[string]any{"items": []any{map[string]any{}}}}, directory); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(directory, "fonts")); err == nil {
		t.Error("a fonts directory was written for a document without linked fonts")
	}
}

func TestWriteFilesRefusesAFontThatChanged(t *testing.T) {
	document, source := linkedFont(t, "font bytes")
	if err := os.WriteFile(source, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFiles(document, t.TempDir()); !errors.Is(err, (stagefail.Failure{Message: "Linked font changed: face.otf"})) {
		t.Fatalf("changed font: %v", err)
	}
}

func TestReadSourcePathAcceptsForwardSlashExportPaths(t *testing.T) {
	got := readSourcePath("C:/texlive/2026/face.otf", func(p string) string { return strings.ReplaceAll(p, "/", `\`) })
	want := `C:\texlive\2026\face.otf`
	if got != want {
		t.Errorf("readSourcePath = %q, want %q", got, want)
	}
	document, source := linkedFont(t, "slashed bytes")
	items := document["fonts"].(map[string]any)["items"].([]any)
	items[0].(map[string]any)["file"].(map[string]any)["source"] = filepath.ToSlash(source)
	directory := t.TempDir()
	if err := WriteFiles(document, directory); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "fonts", "0123456789abcdef-face.otf"))
	if err != nil || string(data) != "slashed bytes" {
		t.Errorf("slashed WriteFiles = %q, %v", data, err)
	}
}
