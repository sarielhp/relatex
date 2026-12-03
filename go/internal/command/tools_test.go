package command

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// writeProgram writes an executable file named name (name.exe on Windows) in directory.
func writeProgram(t *testing.T, directory, name string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// Ghostscript's setting finds the gs program on PATH; the configuration's path comes before it and
// RELATEX_GHOSTSCRIPT before both (decision 129, amendment 6).
func TestGhostscriptIsFoundAsGs(t *testing.T) {
	directory := t.TempDir()
	onPath := writeProgram(t, filepath.Join(directory, "path"), "gs")
	configured := writeProgram(t, filepath.Join(directory, "opt", "bin"), "gs")
	variable := writeProgram(t, filepath.Join(directory, "variable"), "gs-10")
	t.Setenv("PATH", filepath.Dir(onPath))
	t.Setenv("RELATEX_GHOSTSCRIPT", "")
	t.Cleanup(func() { ConfigureTools(nil) })
	if path, source := Locate("ghostscript"); path != onPath || source != "PATH" {
		t.Errorf("PATH: %q from %q", path, source)
	}
	ConfigureTools(map[string]string{"ghostscript": configured})
	if path, source := Locate("ghostscript"); path != configured || source != "config" {
		t.Errorf("config: %q from %q", path, source)
	}
	t.Setenv("RELATEX_GHOSTSCRIPT", variable)
	if path, source := Locate("ghostscript"); path != variable || source != "RELATEX_GHOSTSCRIPT" {
		t.Errorf("variable: %q from %q", path, source)
	}
}

// A tool whose name has a dash is named by a variable a shell can export.
func TestToolVariableHasNoDash(t *testing.T) {
	for name, want := range map[string]string{"rsvg-convert": "RELATEX_RSVG_CONVERT", "fc-list": "RELATEX_FC_LIST",
		"qpdf": "RELATEX_QPDF"} {
		if got := ToolVariable(name); got != want {
			t.Errorf("ToolVariable(%q) = %q, want %q", name, got, want)
		}
	}
	program := writeProgram(t, t.TempDir(), "rsvg-convert")
	t.Setenv("RELATEX_RSVG_CONVERT", program)
	if path, source := Locate("rsvg-convert"); path != program || source != "RELATEX_RSVG_CONVERT" {
		t.Errorf("rsvg-convert: %q from %q", path, source)
	}
}

// Every program relatex starts outside TeX Live may be named in the configuration.
func TestToolNamesCoverTheHelpers(t *testing.T) {
	for _, name := range []string{"ghostscript", "rsvg-convert", "zstd", "fc-list", "bwrap", "pdfinfo", "qpdf"} {
		if !slices.Contains(ToolNames, name) {
			t.Errorf("%s is not a tools setting", name)
		}
	}
}
