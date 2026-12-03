package input

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func raceFailure(run func()) (message string) {
	defer func() {
		switch recovered := recover().(type) {
		case nil:
		case error:
			message = recovered.Error()
		default:
			panic(recovered)
		}
	}()
	run()
	return ""
}

// writeRaceSource writes a small symlink-free paper directory.
func writeRaceSource(t *testing.T) string {
	t.Helper()
	source := filepath.Join(t.TempDir(), "paper")
	files := map[string]string{
		"main.tex":   "\\documentclass{article}\n\\begin{document}x\\end{document}\n",
		"prefix.tex": "\\begin{document}\n",
		"figs/a.txt": strings.Repeat("figure ", 100),
	}
	for name, text := range files {
		path := filepath.Join(source, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return source
}

func TestConcurrentCaptureAndSelection(t *testing.T) {
	source := writeRaceSource(t)
	root := t.TempDir()
	const workers = 6
	var wait sync.WaitGroup
	for index := range workers {
		wait.Go(func() {
			directory := filepath.Join(root, strconv.Itoa(index))
			if err := os.MkdirAll(directory, 0o755); err != nil {
				t.Errorf("mkdir: %v", err)
				return
			}
			archive := Capture(source, directory, "", nil, Companions)
			if archive.Manifest["main"] != "main.tex" {
				t.Errorf("main = %v", archive.Manifest["main"])
				return
			}
			if selected := archive.SelectMain("main.tex", nil); selected != "main.tex" {
				t.Errorf("SelectMain = %q", selected)
			}
			if _, err := os.Stat(filepath.Join(directory, "input", "inventory.json")); err != nil {
				t.Errorf("inventory: %v", err)
			}
		})
	}
	wait.Wait()
}

func TestMissingMainAndMissingPath(t *testing.T) {
	source := writeRaceSource(t)
	directory := filepath.Join(t.TempDir(), "stage")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	archive := Capture(source, directory, "", nil, Companions)
	want := "Requested main is outside the archive, missing, or not a .tex file"
	if got := raceFailure(func() { archive.SelectMain("missing.tex", nil) }); got != want {
		t.Errorf("missing main: %q", got)
	}
	if got := raceFailure(func() {
		NewArchive(filepath.Join(t.TempDir(), "absent.zip"), filepath.Join(t.TempDir(), "out"))
	}); got == "" {
		t.Error("a missing archive path was accepted")
	}
}

func TestMalformedArchivesAreRefused(t *testing.T) {
	garbage := filepath.Join(t.TempDir(), "garbage.zip")
	if err := os.WriteFile(garbage, []byte("not a zip archive"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := raceFailure(func() { NewArchive(garbage, filepath.Join(t.TempDir(), "out")) }); !strings.Contains(got, "ZIP") {
		t.Errorf("garbage archive: %q", got)
	}

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.Create("main.tex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write([]byte("\\begin{document}x\\end{document}\n")); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	data := buffer.Bytes()
	truncated := filepath.Join(t.TempDir(), "truncated.zip")
	if err = os.WriteFile(truncated, data[:len(data)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	if got := raceFailure(func() { NewArchive(truncated, filepath.Join(t.TempDir(), "out")) }); !strings.Contains(got, "ZIP") {
		t.Errorf("truncated archive: %q", got)
	}
}
