package engine

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
)

// raceLogs are empty, truncated, binary and adversarial inputs the engine parsers must read
// without a runtime panic.
var raceLogs = []string{
	"",
	"\n",
	"\x00\xff\xfe not UTF-8",
	"! Undefined control sequence.\n\\foo\n",
	"! Undefined control sequence.\n\\pdfoutput\nl.3 \\pdfoutput",
	"! Font \\T2A/cmr/m/n/10=larm1000 at 10pt not loadable: metric data",
	"LaTeX Warning: File `one.eps' not found on input line 7.\n",
	"Rerun to get cross-references right.",
	strings.Repeat("x", 100000),
	"lualatex.lua:12: a message that TeX wrapped at the",
	"! Emergency stop.\n",
}

// TestMalformedEngineLogsAreReadSafely exercises the log, log-error and diagnostic parsers on
// malformed and truncated streams.
func TestMalformedEngineLogsAreReadSafely(t *testing.T) {
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "main.tex"), []byte("line one\n\\foo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, text := range raceLogs {
		_ = rerunLines(text)
		errors := logErrorLines(text)
		if len(errors) > maxLogErrors {
			t.Fatalf("logErrorLines kept %d errors", len(errors))
		}
		_ = compatibilityRequests(text)
		_ = warningRequests(text)
		_ = undefinedNames(text)
		_ = unmappedNonASCII(text)
		_ = describeTeXFailure(errors, source)
		_ = unresolvedFailure(text, 3, "pass-3.log")
	}
}

// TestMalformedRecorderFilesAreReadSafely covers the .fls reader and its dependency digests.
func TestMalformedRecorderFilesAreReadSafely(t *testing.T) {
	directory := t.TempDir()
	outside := filepath.Join(t.TempDir(), "shared.sty")
	if err := os.WriteFile(outside, []byte("\\relax\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	recorder := filepath.Join(directory, "main.fls")
	if err := os.WriteFile(recorder, []byte("INPUT\nOUTPUT \r\nINPUT "+filepath.ToSlash(outside)+"\r\n"+
		"INPUT \x00\xff\nOUTPUT relative.aux\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	names, ok := recordedNames(recorder)
	if !ok || !names["shared.sty"] || !names["relative.aux"] {
		t.Fatalf("recorded names = %v (%v)", names, ok)
	}
	if _, ok := recordedNames(filepath.Join(directory, "missing.fls")); ok {
		t.Fatal("a missing recorder file was read")
	}
	if _, ok := recordedNames(directory); ok {
		t.Fatal("a directory was read as a recorder file")
	}
	dependencies := recordedDependencies(recorder, t.TempDir(), directory)
	if len(dependencies) != 1 || dependencies[0].Path != outside {
		t.Fatalf("dependencies = %+v", dependencies)
	}
}

// TestMalformedAuxBibliographyIsRefusedSafely drives the .aux bibliography reader on truncated,
// binary and half-written files.
func TestMalformedAuxBibliographyIsRefusedSafely(t *testing.T) {
	root := t.TempDir()
	source, output, working := filepath.Join(root, "source"), filepath.Join(root, "output"), filepath.Join(root, "working")
	for _, path := range []string{source, output, working} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	aux := filepath.Join(output, "main.aux")
	b := build{job: "main", source: source, output: output, working: working}
	probe := &Probe{}
	for _, text := range []string{
		"",
		"\\bibdata{",
		"\\bibdata{a,b}",
		"\\bibdata{a}\n\\bibstyle{plain}\n",
		"\x00\xff\xfe",
		strings.Repeat("\\citation{x}", 1000),
	} {
		if err := os.WriteFile(aux, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = probe.bibliographyRequest(b)
	}
	if err := os.WriteFile(aux, []byte("\\bibdata{a,b}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	first := probe.bibliographyRequest(b)
	again := probe.bibliographyRequest(b)
	if len(first) != 2 || first[0] != "bibtex" || strings.Join(first, "/") != strings.Join(again, "/") {
		t.Fatalf("bibliography request = %v, then %v", first, again)
	}
}

// TestHostPathEdgeCases keeps an empty, relative or home path from escaping the author's
// directory or the sandbox.
func TestHostPathEdgeCases(t *testing.T) {
	t.Setenv("TZ", "UTC")
	home := filepath.Join(t.TempDir(), "home", "example")
	if got := absoluteEntry("", "/work", home); got != "" {
		t.Fatalf("empty entry = %q", got)
	}
	if got := absoluteEntry(".", "/work", home); got != "." {
		t.Fatalf("dot entry = %q", got)
	}
	for _, entry := range []string{"~/styles//", "!!~/styles", "~"} {
		got := absoluteEntry(entry, "/work", home)
		if !strings.Contains(got, strings.TrimPrefix(entry, "!!")) && !strings.Contains(got, home) {
			t.Fatalf("entry %q became %q", entry, got)
		}
	}
	var none *Host
	if got := none.searchPath("/collector"); got == "" {
		t.Fatal("a build without a host has kpathsea's default path")
	}
	if paths, recursive := none.directories(); len(paths) != 0 || len(recursive) != 0 {
		t.Fatalf("a host without a path searched %v", paths)
	}
	if len(none.mounts()) != 0 || none.clone() != nil || none.Fingerprint() != "" {
		t.Fatal("a nil host must stay empty")
	}
	host := SearchHost(command.SearchList("styles//", ".", ""), t.TempDir())
	if len(host.SearchPath) != 3 || !filepath.IsAbs(host.SearchPath[0]) {
		t.Fatalf("search path = %q", host.SearchPath)
	}
}

// TestConcurrentEngineParsers reads one log, recorder file and host from many goroutines.
func TestConcurrentEngineParsers(t *testing.T) {
	directory := t.TempDir()
	recorder := filepath.Join(directory, "main.fls")
	if err := os.WriteFile(recorder, []byte("INPUT /shared/main.tex\nOUTPUT main.aux\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text := strings.Join(raceLogs, "\n")
	host := SearchHost("styles//:.", "/work")
	source := t.TempDir()
	var workers sync.WaitGroup
	for range 12 {
		workers.Go(func() {
			for range 30 {
				if got := rerunLines(text); got == nil {
					t.Error("rerunLines returned nil")
					return
				}
				if got := logErrorLines(text); len(got) > maxLogErrors {
					t.Errorf("logErrorLines = %d", len(got))
					return
				}
				_ = compatibilityRequests(text)
				_ = undefinedNames(text)
				_ = warningRequests(text)
				_, _ = recordedNames(recorder)
				_ = recordedDependencies(recorder, source, directory)
				_ = host.searchPath("/collector")
			}
		})
	}
	workers.Wait()
}
