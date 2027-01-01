package pipeline

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/collectbundle"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/input"
	"github.com/sarielhp/relatex/internal/ojson"
)

func TestCollectRequiresBundleDir(t *testing.T) {
	_, _, err := Collect(CollectOptions{Root: t.TempDir(), Input: t.TempDir()})
	if err == nil {
		t.Fatal("expected error when BundleDir is empty")
	}
}

func TestExportFromBundleRejectsCorruptBundle(t *testing.T) {
	if _, err := ExportFromBundle(nil, ExportOptions{Root: t.TempDir(), Work: t.TempDir()}); err == nil {
		t.Fatal("expected error for nil bundle")
	}
	dir := t.TempDir()
	b := &collectbundle.Bundle{
		Dir: dir,
		Manifest: collectbundle.Manifest{
			CollectorSchemaVersion: "wrong/v0",
		},
	}
	if _, err := ExportFromBundle(b, ExportOptions{Root: t.TempDir(), Work: t.TempDir()}); err == nil {
		t.Fatal("expected error for mismatched schema version")
	}
	// Create a valid-schema bundle with a tampered file.
	srcDir := t.TempDir()
	arch := filepath.Join(srcDir, "archive")
	probe := filepath.Join(srcDir, "probe")
	out := filepath.Join(probe, "external", "output")
	if err := os.MkdirAll(arch, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(arch, "inventory.json"), []byte(`{"main":"a.tex","zip_sha256":"x","files":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(out, "a.pdf")
	if err := os.WriteFile(pdf, []byte("%PDF-1.7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bundleDir := filepath.Join(t.TempDir(), "bundle")
	sealed, err := collectbundle.Seal(collectbundle.SealOptions{
		DestDir:    bundleDir,
		ArchiveDir: arch,
		ProbeDir:   probe,
		PDFPath:    pdf,
		Main:       "a.tex",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sealed.PDFPath(), []byte("%PDF-1.7 tampered!\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ExportFromBundle(sealed, ExportOptions{Root: t.TempDir(), Work: t.TempDir()}); err == nil {
		t.Fatal("expected error for tampered bundle artifact")
	}
}

func TestExportOptionsHaveNoTeXFields(t *testing.T) {
	forbidden := []string{"Input", "Main", "Engine", "Host", "TexInputs", "BibInputs", "BstInputs"}
	typ := reflect.TypeFor[ExportOptions]()
	for i := range typ.NumField() {
		name := typ.Field(i).Name
		if slices.Contains(forbidden, name) {
			t.Fatalf("ExportOptions must not carry TeX/source field %q (decision 206)", name)
		}
	}
}

func TestDegradationEncodeDecodeRoundTrip(t *testing.T) {
	input := []any{
		map[string]any{"layer": "engine", "level": "alert", "reason": "r1", "effect": "e1"},
		ojson.Object{{"layer", "layout"}, {"level", "warning"}, {"reason", "r2"}, {"effect", "e2"}},
	}
	encoded := encodeDegradations(input)
	if len(encoded) != 2 {
		t.Fatalf("encoded len = %d, want 2", len(encoded))
	}
	decoded := decodeDegradations(encoded)
	if len(decoded) != 2 {
		t.Fatalf("decoded len = %d, want 2", len(decoded))
	}
	first := decoded[0].(ojson.Object)
	if first.Get("layer") != "engine" || first.Get("reason") != "r1" {
		t.Fatalf("unexpected decoded first entry: %v", first)
	}
	second := decoded[1].(ojson.Object)
	if second.Get("layer") != "layout" || second.Get("effect") != "e2" {
		t.Fatalf("unexpected decoded second entry: %v", second)
	}
}

func TestExportPipelineOptionsForcesZeroEngine(t *testing.T) {
	b := &collectbundle.Bundle{Dir: t.TempDir()}
	opts := exportPipelineOptions(b, ExportOptions{
		Root:    t.TempDir(),
		Work:    t.TempDir(),
		Formats: []string{"html"},
		Jobs:    4,
	})
	if opts.Engine != "" {
		t.Fatalf("exportPipelineOptions Engine = %q, want empty (zero TeXLive)", opts.Engine)
	}
	if opts.Jobs != 4 {
		t.Fatalf("exportPipelineOptions Jobs = %d, want 4", opts.Jobs)
	}
	if opts.Publish == nil || *opts.Publish {
		t.Fatalf("exportPipelineOptions Publish = %v, want false", opts.Publish)
	}
}

func TestPublishSidecarProductsCopiesFilesAndInvokesCallback(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	paperDir := t.TempDir()
	productDir := t.TempDir()
	probeOut := filepath.Join(t.TempDir(), "probe", "external", "output")
	if err := os.MkdirAll(probeOut, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ path, body string }{
		{filepath.Join(productDir, "paper.pdf"), "%PDF-1.7\n"},
		{filepath.Join(productDir, "paper.synctex.gz"), "synctex"},
		{filepath.Join(probeOut, "paper.bbl"), "\\begin{thebibliography}{}\n"},
	} {
		if err := os.WriteFile(item.path, []byte(item.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b := &collectbundle.Bundle{
		Dir: filepath.Dir(filepath.Dir(filepath.Dir(probeOut))),
		Manifest: collectbundle.Manifest{
			Main:   "paper.tex",
			PDFRel: "probe/external/output/paper.pdf",
		},
	}
	var got []string
	publish := true
	err := PublishSidecarProducts(Options{
		Input:   paperDir,
		Publish: &publish,
		Published: func(paths []string) {
			got = paths
		},
	}, b, productDir)
	if err != nil {
		t.Fatalf("PublishSidecarProducts failed: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("published count = %d (%v), want 3", len(got), got)
	}
	for _, name := range []string{"paper.pdf", "paper.synctex.gz", "paper.bbl"} {
		if _, statErr := os.Stat(filepath.Join(paperDir, name)); statErr != nil {
			t.Fatalf("missing published sidecar %s: %v", name, statErr)
		}
	}
}

func TestBundleFLSPrefixesMapsWorkingAndProbeDirs(t *testing.T) {
	bundleDir := t.TempDir()
	outDir := filepath.Join(bundleDir, "probe", "external", "output")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldProbe := "/old/attempt/layers/02-engine/source-probe-1"
	oldWork := oldProbe + "/external/working"
	// LaTeX runs in the main file's directory, which may be a folder of the paper (decision 093).
	flsContent := "PWD " + oldWork + "/sub\nINPUT " + oldWork + "/sub/paper.tex\n"
	if err := os.WriteFile(filepath.Join(outDir, "paper.fls"), []byte(flsContent), 0o644); err != nil {
		t.Fatal(err)
	}
	b := &collectbundle.Bundle{
		Dir: bundleDir,
		Manifest: collectbundle.Manifest{
			ProbeRel:  "probe",
			Artifacts: collectbundle.Artifacts{FLS: []string{"probe/external/output/paper.fls"}},
		},
	}
	prefixes := bundleFLSPrefixes(b)
	wantWork := filepath.Join(bundleDir, "probe", "external", "working")
	wantProbe := filepath.Join(bundleDir, "probe")
	if prefixes.Get(oldWork) != wantWork {
		t.Fatalf("working prefix = %v, want %q", prefixes.Get(oldWork), wantWork)
	}
	if prefixes.Get(oldProbe) != wantProbe {
		t.Fatalf("probe prefix = %v, want %q", prefixes.Get(oldProbe), wantProbe)
	}
	if prefixes.Has(oldWork + "/sub") {
		t.Fatal("the main file's directory is taken for the paper's root")
	}
}

func TestTaggedConfigurationZeroEngine(t *testing.T) {
	c := &conversion{options: Options{Root: t.TempDir(), Engine: ""}}
	cfg := c.taggedConfiguration()
	if got := cfg.Get("toolchain"); got != "bundle" {
		t.Fatalf("taggedConfiguration toolchain with empty Engine = %v, want %q", got, "bundle")
	}
}

func TestBundleAltTextAndSourceLintRespectAuthorDir(t *testing.T) {
	authorDir := t.TempDir()
	archiveDir := t.TempDir()
	cChained := &conversion{
		options:    Options{Root: t.TempDir()},
		input:      t.TempDir(),
		archive:    &input.Archive{Directory: archiveDir, Manifest: map[string]any{"main": "sub/paper.tex"}},
		stageState: stageState{fromBundle: true, bundleSourceDir: authorDir},
	}
	wantAuthorAlt := filepath.Join(authorDir, figdesc.FileName)
	if got := cChained.altTextPath(); got != wantAuthorAlt {
		t.Fatalf("chained altTextPath = %q, want %q", got, wantAuthorAlt)
	}

	cStandalone := &conversion{
		options:    Options{Root: t.TempDir()},
		input:      t.TempDir(),
		archive:    &input.Archive{Directory: archiveDir, Manifest: map[string]any{"main": "sub/paper.tex"}},
		stageState: stageState{fromBundle: true},
	}
	wantArchiveAlt := filepath.Join(archiveDir, "files", "sub", figdesc.FileName)
	if got := cStandalone.altTextPath(); got != wantArchiveAlt {
		t.Fatalf("standalone altTextPath = %q, want %q", got, wantArchiveAlt)
	}
	_, note, _ := cStandalone.sourceLint("sub/paper.tex", nil)
	if note == "" {
		t.Fatal("standalone bundle sourceLint should return archive note when AuthorDir is empty")
	}
}

func TestSearchEnvHashIncludesSourceFonts(t *testing.T) {
	hTrue := SearchEnv{Hermetic: true, SourceFonts: true}.Hash()
	hFalse := SearchEnv{Hermetic: true}.Hash()
	if hTrue == hFalse {
		t.Fatalf("SearchEnvHash must differ when sourceFonts toggles (%q == %q)", hTrue, hFalse)
	}
}
