package collectbundle

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestSealRecordsTheSearchPath(t *testing.T) {
	f := makeFixture(t)
	dir := filepath.Join(t.TempDir(), "bundle")
	const searchPath = "../styles//:.:"
	b, err := Seal(SealOptions{
		DestDir:        dir,
		ArchiveDir:     f.archiveDir,
		ProbeDir:       f.probeDir,
		PDFPath:        f.pdfPath,
		InputPath:      f.projectDir,
		InputSHA256:    "sha-archive-test",
		Main:           "main.tex",
		Engine:         "lualatex",
		RelatexVersion: "0.3.64",
		AuthorMath:     true,
		FLSProjectRoot: f.projectDir,
		TexSearchPath:  searchPath,
	})
	if err != nil {
		t.Fatalf("Seal failed: %v", err)
	}
	if b.Manifest.TexSearchPath != searchPath {
		t.Fatalf("Manifest.TexSearchPath = %q, want %q", b.Manifest.TexSearchPath, searchPath)
	}
	reopened, err := OpenAndValidate(dir)
	if err != nil {
		t.Fatalf("OpenAndValidate failed: %v", err)
	}
	if reopened.Manifest.TexSearchPath != searchPath {
		t.Fatalf("reopened Manifest.TexSearchPath = %q, want %q", reopened.Manifest.TexSearchPath, searchPath)
	}
}

func TestSealKeepsExtraDependencies(t *testing.T) {
	f := makeFixture(t)
	content := []byte("staged bibliography style\n")
	extraPath := filepath.Join(t.TempDir(), "staged-bib.bst")
	if err := os.WriteFile(extraPath, content, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	dep := Dependency{
		Path:   extraPath,
		SHA256: hex.EncodeToString(sum[:]),
		Size:   int64(len(content)),
	}
	dir := filepath.Join(t.TempDir(), "bundle")
	b, err := Seal(SealOptions{
		DestDir:        dir,
		ArchiveDir:     f.archiveDir,
		ProbeDir:       f.probeDir,
		PDFPath:        f.pdfPath,
		InputPath:      f.projectDir,
		InputSHA256:    "sha-archive-test",
		Main:           "main.tex",
		Engine:         "lualatex",
		RelatexVersion: "0.3.64",
		AuthorMath:     true,
		FLSProjectRoot: f.projectDir,
		ExtraDeps:      []Dependency{dep},
	})
	if err != nil {
		t.Fatalf("Seal failed: %v", err)
	}
	found := false
	for _, got := range b.Manifest.FLSDeps {
		if got.Path == dep.Path && got.SHA256 == dep.SHA256 && got.Size == dep.Size {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("Manifest.FLSDeps = %+v, want entry %+v", b.Manifest.FLSDeps, dep)
	}
	if ok, reason := DependenciesMatch(b.Manifest.FLSDeps); !ok {
		t.Fatalf("DependenciesMatch before rewrite = false: %s", reason)
	}
	if err := os.WriteFile(extraPath, []byte("different staged content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, _ := DependenciesMatch(b.Manifest.FLSDeps); ok {
		t.Fatal("DependenciesMatch after rewrite = true, want false")
	}
}
