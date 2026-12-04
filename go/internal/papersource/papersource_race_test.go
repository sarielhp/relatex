package papersource

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestDecodeArtifactManifestRejectsMalformedInputs(t *testing.T) {
	cases := []struct {
		name, data, want string
	}{
		{"truncated", "{", "unexpected"},
		{"array", "[]", "Empty paper artifact inventory"},
		{"empty object", "{}", "Empty paper artifact inventory"},
		{"missing digest", `{"main.tex":{}}`, `key not found: "sha256"`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			manifest, err := decodeArtifactManifest([]byte(test.data))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("decodeArtifactManifest(%q) = %v, %v, want %q", test.data, manifest, err, test.want)
			}
		})
	}
	manifest, err := decodeArtifactManifest([]byte(`{"main.tex":"abc"}`))
	if err != nil || manifest["main.tex"] != "abc" {
		t.Fatalf("decodeArtifactManifest = %v, %v", manifest, err)
	}
}

func TestDecodeSelectedPaperAndProbeReportRejectMalformedInputs(t *testing.T) {
	selected := []struct {
		name, data, want string
	}{
		{"array", "[]", "expected an object"},
		{"missing main", "{}", `key not found: "selected_main"`},
		{"main is a number", `{"selected_main":1,"zip_sha256":"x"}`, "expected a string"},
		{"missing archive digest", `{"selected_main":"main.tex"}`, `key not found: "zip_sha256"`},
	}
	for _, test := range selected {
		t.Run("selected "+test.name, func(t *testing.T) {
			if _, err := decodeSelectedPaper([]byte(test.data)); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("decodeSelectedPaper(%q) = %v, want %q", test.data, err, test.want)
			}
		})
	}
	probe := []struct {
		name, data, want string
	}{
		{"missing results", "{}", `key not found: "results"`},
		{"results is an array", `{"results":[]}`, "expected an object"},
		{"compatibility row is not an object", `{"results":{},"compatibility":[1]}`, "expected an object"},
		{"hook fallback loses its list", `{"results":{},"hook_fallbacks":[{"lost":1}]}`, "expected an array"},
	}
	for _, test := range probe {
		t.Run("probe "+test.name, func(t *testing.T) {
			if _, err := decodeProbeReport([]byte(test.data)); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("decodeProbeReport(%q) = %v, want %q", test.data, err, test.want)
			}
		})
	}
	if report, err := decodeProbeReport([]byte(`{"results":{"control":{"passes":2}}}`)); err != nil || report.Results["control"].Passes != 2 {
		t.Fatalf("decodeProbeReport = %+v, %v", report, err)
	}
}

func TestReadPageDecorationsRejectsMalformedFrontmatterRecords(t *testing.T) {
	cases := []struct {
		name, want string
		records    []map[string]any
	}{
		{"candidate without identity", `key not found: "candidate"`, []map[string]any{{"kind": "candidate"}}},
		{"candidate identity is text", "expected an integer", []map[string]any{{"kind": "candidate", "candidate": "one"}}},
		{"font without identity", `key not found: "font"`, []map[string]any{{"kind": "font", "type": "declared"}}},
		{"font without sequence", `key not found: "seq"`, []map[string]any{{"kind": "font", "type": "declared", "font": int64(1)}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			rows, dropped, err := readPageDecorations(test.records, "synthetic")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("readPageDecorations = %v, %d, %v, want %q", rows, dropped, err, test.want)
			}
		})
	}
	rows, dropped, err := readPageDecorations(nil, "synthetic")
	if err != nil || len(rows) != 0 || dropped != 0 {
		t.Fatalf("readPageDecorations(nil) = %v, %d, %v", rows, dropped, err)
	}
}

func TestGlyphMapReadersRejectMalformedPages(t *testing.T) {
	source := glyphMapTestSource(t, `{"page":1,"glyphs":`)
	if _, err := source.eachGlyphPage(func(glyphMapPage) (bool, error) { return true, nil }); err == nil ||
		!strings.Contains(err.Error(), "Invalid glyph map") {
		t.Fatalf("eachGlyphPage malformed = %v", err)
	}
	if leaves, err := source.glyphMap()(); err == nil {
		t.Fatalf("glyphMap malformed = %v leaves, %v", len(leaves), err)
	}

	empty := glyphMapTestSource(t, "")
	if stopped, err := empty.eachGlyphPage(func(glyphMapPage) (bool, error) { return true, nil }); !stopped || err != nil {
		t.Fatalf("eachGlyphPage empty = %t, %v", stopped, err)
	}
	if leaves, err := empty.glyphMap()(); err != nil || len(leaves) != 0 {
		t.Fatalf("glyphMap empty = %v, %v", leaves, err)
	}

	valid := glyphMapTestSource(t, `{"page":1,"glyphs":{"text":["a","b"]}}`)
	pages := 0
	if stopped, err := valid.eachGlyphPage(func(glyphMapPage) (bool, error) { pages++; return true, nil }); !stopped || err != nil || pages != 1 {
		t.Fatalf("eachGlyphPage valid = %t, %d pages, %v", stopped, pages, err)
	}
	if leaves, err := valid.glyphMap()(); err != nil || len(leaves) != 2 {
		t.Fatalf("glyphMap valid = %v, %v", leaves, err)
	}
}

func glyphMapTestSource(t *testing.T, content string) *Source {
	t.Helper()
	directory := t.TempDir()
	name := "external/output/pass-2.jsonl.glyphs.jsonl"
	path := filepath.Join(directory, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Source{Root: directory, directory: directory, streamPath: "external/output/pass-2.jsonl",
		manifest: map[string]string{name: digest([]byte(content))}}
}

func TestNewAndContractsRefuseMissingEvidence(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "absent")
	if _, err := New(t.TempDir(), absent, Options{}, nil); err == nil || !strings.Contains(err.Error(), "Invalid paper evidence") {
		t.Fatalf("New(missing directory) = %v", err)
	}
	if _, err := New(t.TempDir(), t.TempDir(), Options{}, nil); err == nil || !strings.Contains(err.Error(), "Invalid paper evidence") {
		t.Fatalf("New(empty evidence) = %v", err)
	}
	root := t.TempDir()
	if err := ValidateContracts(root, map[string]any{}, map[string]any{}); err == nil {
		t.Fatal("ValidateContracts accepted a missing schema root")
	}
	schemas := filepath.Join(root, "schemas")
	if err := os.MkdirAll(schemas, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(schemas, "reconcile-diagnostics.schema.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateContracts(root, map[string]any{}, map[string]any{}); err == nil {
		t.Fatal("ValidateContracts accepted a malformed schema")
	}
}

func TestConcurrentReadOnlyInspectionHelpers(t *testing.T) {
	directory := t.TempDir()
	glyphName := "external/output/pass-2.jsonl.glyphs.jsonl"
	glyphPath := filepath.Join(directory, filepath.FromSlash(glyphName))
	if err := os.MkdirAll(filepath.Dir(glyphPath), 0o755); err != nil {
		t.Fatal(err)
	}
	glyphBytes := []byte(`{"page":1,"glyphs":{"text":["a"]}}` + "\n")
	if err := os.WriteFile(glyphPath, glyphBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	source := &Source{Root: directory, directory: directory, streamPath: "external/output/pass-2.jsonl",
		manifest: map[string]string{glyphName: digest(glyphBytes)}}
	manifestBytes := []byte(`{"main.tex":"abc"}`)
	selectedBytes := []byte(`{"id":"synthetic","selected_main":"main.tex","zip_sha256":"abc"}`)
	probeBytes := []byte(`{"id":"synthetic","results":{"control":{"passes":2},"external":{"passes":2}}}`)
	records := []map[string]any{
		{"kind": "flow_candidate", "owner": int64(1), "entity": int64(1), "items": []any{
			map[string]any{"type": "text", "text": "Synthetic"},
		}},
	}

	const workers = 8
	failures := make(chan string, workers)
	var group sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for pass := 0; pass < 5; pass++ {
				if manifest, err := decodeArtifactManifest(manifestBytes); err != nil || manifest["main.tex"] != "abc" {
					failures <- "decodeArtifactManifest: " + messageOf(err)
					return
				}
				if selected, err := decodeSelectedPaper(selectedBytes); err != nil || selected.ID != "synthetic" {
					failures <- "decodeSelectedPaper: " + messageOf(err)
					return
				}
				if probe, err := decodeProbeReport(probeBytes); err != nil || probe.Results["control"].Passes != 2 {
					failures <- "decodeProbeReport: " + messageOf(err)
					return
				}
				if _, _, err := readPageDecorations(nil, "synthetic"); err != nil {
					failures <- "readPageDecorations: " + err.Error()
					return
				}
				if owners, err := decodeOwnerStreamRecords(records); err != nil || len(owners) != 1 {
					failures <- "decodeOwnerStreamRecords: " + messageOf(err)
					return
				}
				if leaves, err := source.glyphMap()(); err != nil || len(leaves) != 1 {
					failures <- "glyphMap: " + messageOf(err)
					return
				}
				if stopped, err := source.eachGlyphPage(func(glyphMapPage) (bool, error) { return true, nil }); !stopped || err != nil {
					failures <- "eachGlyphPage: " + messageOf(err)
					return
				}
			}
		}()
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
}

func messageOf(err error) string {
	if err == nil {
		return "nil error"
	}
	return err.Error()
}
