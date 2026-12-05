package exportwriter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/epub"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestOrderedKeepsNamedKeysFirst(t *testing.T) {
	report := map[string]any{"z": 3, "b": 2, "a": 1, "y": 4}
	got := Ordered(report, "b", "missing", "a")
	want := []string{"b", "a", "y", "z"}
	if len(got) != len(want) {
		t.Fatalf("got %d pairs, want %d", len(got), len(want))
	}
	for index, key := range want {
		if got[index].Key() != key {
			t.Errorf("pair %d = %q, want %q", index, got[index].Key(), key)
		}
	}
	if report["b"] != 2 {
		t.Error("Ordered modified its input")
	}
}

func TestOrderedLossesKeyOrder(t *testing.T) {
	losses := []any{
		map[string]any{"reason": "r", "node": "n", "zzz": true},
		"untouched",
		map[string]any{},
	}
	got := orderedLosses(losses)
	if len(got) != 3 {
		t.Fatalf("got %d entries, want 3", len(got))
	}
	first, ok := got[0].(ojson.Object)
	if !ok {
		t.Fatalf("first entry is %T, want ojson.Object", got[0])
	}
	want := []string{"node", "reason", "zzz"}
	for index, key := range want {
		if first[index].Key() != key {
			t.Errorf("pair %d = %q, want %q", index, first[index].Key(), key)
		}
	}
	if got[1] != "untouched" {
		t.Errorf("non-map entry changed: %v", got[1])
	}
}

func TestWriteRejectsUnknownFormat(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "out")
	w := &Writer{Part: func(string) any { return nil }}
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("Write accepted an unknown format")
		}
		if message := recovered.(error).Error(); message != "Unknown export format" {
			t.Errorf("message = %q", message)
		}
		if _, err := os.Stat(directory); !os.IsNotExist(err) {
			t.Error("unknown format created the directory")
		}
	}()
	w.Write("nope", directory)
}

func TestWriteRejectsExistingDirectory(t *testing.T) {
	directory := t.TempDir()
	w := &Writer{Part: func(string) any { return nil }}
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Fatal("Write accepted an existing directory")
		}
	}()
	w.Write("html", directory)
}

func minimalDocument() map[string]any {
	root := "n-" + strings.Repeat("0", 64)
	return map[string]any{
		"schema_version": "paper-0.1", "profile": "paper-reading-diagnostic-v1",
		"identity": map[string]any{"id": "doc", "input_sha256": strings.Repeat("0", 64)},
		"metadata": map[string]any{"status": "unavailable"}, "root": root,
		"block_order": []any{}, "nodes": map[string]any{root: map[string]any{
			"id": root, "type": "document", "children": []any{},
			"provenance": map[string]any{"inspection_key": "k", "source_hint": "unavailable"},
		}}, "labels": map[string]any{},
		"assets": map[string]any{"status": "unverified"}, "status": "diagnostic",
		"qualified": false, "main_block_order": []any{}, "note_order": []any{},
		"unverified_requirements": paperdoc.Gaps,
	}
}

func TestWriteHTML(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "out")
	document := minimalDocument()
	w := &Writer{Root: "../../..", Part: func(string) any { return document }}
	report := w.Write("html", directory)
	if len(report) == 0 || report[0].Key() != "status" || report[0].Value() != "success" {
		t.Fatalf("report = %v", report)
	}
	for _, name := range []string{"index.html", "export.json"} {
		if _, err := os.Stat(filepath.Join(directory, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRenderRequiresDocumentObject(t *testing.T) {
	w := &Writer{Part: func(string) any { return "text" }}
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Fatal("render accepted a non-object document")
		}
	}()
	w.Write("html", filepath.Join(t.TempDir(), "out"))
}

func TestWriteJSONFormats(t *testing.T) {
	for _, format := range []string{"json", "json.gz"} {
		t.Run(format, func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "out")
			document := minimalDocument()
			w := &Writer{Root: "../../..", Part: func(key string) any {
				if key == "document" {
					return document
				}
				return nil
			}}
			report := w.Write(format, directory)
			name := "document." + format
			if got := report[1].Value(); got != name {
				t.Errorf("file = %v, want %s", got, name)
			}
			if _, err := os.Stat(filepath.Join(directory, name)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		})
	}
}

func TestWriteSemanticFormats(t *testing.T) {
	for _, test := range []struct{ format, name string }{{"markdown", "document.md"}, {"typst", "document.typ"}} {
		t.Run(test.format, func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "out")
			document := minimalDocument()
			w := &Writer{Root: "../../..", Part: func(key string) any {
				if key == "document" {
					return document
				}
				return nil
			}, AllowFallback: "image"}
			report := w.Write(test.format, directory)
			if got := report[0].Value(); got != "success" {
				t.Errorf("status = %v, want success", got)
			}
			if got := report[1].Value(); got != test.name {
				t.Errorf("file = %v, want %s", got, test.name)
			}
			if _, err := os.Stat(filepath.Join(directory, test.name)); err != nil {
				t.Errorf("%s: %v", test.name, err)
			}
		})
	}
}

func TestWriteTypstSource(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "out")
	w := &Writer{Root: "../../..", Part: func(key string) any {
		if key == "document" {
			return minimalDocument()
		}
		return nil
	}}
	report := w.Write("typst-source", directory)
	if got := report[1].Value(); got != "main.typ" {
		t.Errorf("file = %v, want main.typ", got)
	}
	if _, err := os.Stat(filepath.Join(directory, "main.typ")); err != nil {
		t.Errorf("main.typ: %v", err)
	}
}

func TestWritePDFUAWithoutSourcesFails(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "out")
	w := &Writer{Part: func(string) any { return minimalDocument() }}
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("pdf-ua succeeded without a tagged PDF writer")
		}
		if message := recovered.(error).Error(); message != "The tagged PDF needs the sources: convert them, not a bundle" {
			t.Errorf("message = %q", message)
		}
		if _, err := os.Stat(filepath.Join(directory, "export-failure.json")); err != nil {
			t.Errorf("export-failure.json: %v", err)
		}
	}()
	w.Write("pdf-ua", directory)
}

func TestWritePDFUACallsTaggedWriter(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "out")
	called := ""
	w := &Writer{Part: func(string) any { return minimalDocument() }, Tagged: func(target string) ojson.Object {
		called = target
		return ojson.Object{{"status", "tagged"}}
	}}
	report := w.Write("pdf-ua", directory)
	if called != directory {
		t.Errorf("Tagged directory = %q, want %q", called, directory)
	}
	if got := report[0].Value(); got != "tagged" {
		t.Errorf("status = %v, want tagged", got)
	}
	if _, err := os.Stat(filepath.Join(directory, "export.json")); err != nil {
		t.Errorf("export.json: %v", err)
	}
}

func TestWriteEPUB(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "out")
	document := minimalDocument()
	w := &Writer{Root: "../../..", Part: func(key string) any {
		if key == "document" {
			return document
		}
		return nil
	}, EPUB: epub.Options{Name: "paper", Source: strings.Repeat("a", 64), Modified: "2024-01-01T00:00:00Z"}}
	report := w.Write("epub", directory)
	if got := report[0].Value(); got != "success" {
		t.Errorf("status = %v, want success", got)
	}
	if _, err := os.Stat(filepath.Join(directory, "paper.epub")); err != nil {
		t.Errorf("paper.epub: %v", err)
	}
}

func TestWriteTypstSourceCompiles(t *testing.T) {
	if command.Resolve("typst") == "" {
		t.Skip("typst compiler unavailable")
	}
	directory := filepath.Join(t.TempDir(), "out")
	document := minimalDocument()
	w := &Writer{Root: "../../..", Part: func(key string) any {
		if key == "document" {
			return document
		}
		return nil
	}, CompileTypst: true}
	report := w.Write("typst-source", directory)
	found := false
	for _, pair := range report {
		if pair.Key() == "compilation" {
			found = true
			if got := pair.Value().(ojson.Object)[0].Value(); got != "compiled" {
				t.Errorf("compilation status = %v, want compiled", got)
			}
		}
	}
	if !found {
		t.Fatal("report has no compilation")
	}
	if _, err := os.Stat(filepath.Join(directory, "main.pdf")); err != nil {
		t.Errorf("main.pdf: %v", err)
	}
}

func TestWritePDFWithoutLayoutFails(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "out")
	w := &Writer{Part: func(key string) any {
		if key == "document" {
			return minimalDocument()
		}
		return nil
	}}
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Fatal("pdf succeeded without a reconstruction layout")
		}
		if _, err := os.Stat(filepath.Join(directory, "export-failure.json")); err != nil {
			t.Errorf("export-failure.json: %v", err)
		}
	}()
	w.Write("pdf", directory)
}

func TestWriteTypstCompilesDocumentPDF(t *testing.T) {
	if command.Resolve("typst") == "" {
		t.Skip("typst compiler not available")
	}
	directory := filepath.Join(t.TempDir(), "out")
	w := &Writer{
		Root:         "../../..",
		CompileTypst: true,
		Part: func(key string) any {
			if key == "document" {
				return minimalDocument()
			}
			return nil
		},
	}
	report := w.Write("typst", directory)
	found := false
	for _, pair := range report {
		if pair.Key() == "compilation" {
			found = true
			obj, ok := pair.Value().(ojson.Object)
			if !ok {
				t.Fatalf("compilation = %T, want ojson.Object", pair.Value())
			}
			if got := obj[0].Value(); got != "compiled" {
				t.Errorf("compilation status = %v, want compiled", got)
			}
		}
	}
	if !found {
		t.Fatal("report has no compilation")
	}
	if _, err := os.Stat(filepath.Join(directory, "document.pdf")); err != nil {
		t.Errorf("document.pdf: %v", err)
	}
}
