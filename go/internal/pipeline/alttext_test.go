package pipeline

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/input"
)

// books/0003 (decision 136): a ZIP that carries relatex/alt.toml beside its main file (a store
// item's author files) is read as the paper's sidecar; a ZIP input once read none, and the
// author's 411 reviewed descriptions never reached the export.
func TestAZipCarriesItsSidecarBesideTheMainFile(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := diagnostics.LoadProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	zip := filepath.Join(work, "paper.zip")
	if err := os.WriteFile(zip, []byte("PK"), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(work, "input")
	sidecar := filepath.Join(archive, "files", "book", "relatex", "alt.toml")
	if err := os.MkdirAll(filepath.Dir(sidecar), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sidecar, []byte("[figs.absent]\nalt = \"A figure the paper does not have\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &conversion{input: zip, diagnostics: diagnostics.New(profile, nil, false),
		document: map[string]any{"nodes": map[string]any{}, "block_order": []any{}, "assets": map[string]any{"items": map[string]any{}}}}
	if got := c.altTextPath(); got != "" {
		t.Fatalf("before the input is captured: %q, want none", got)
	}
	c.archive = &input.Archive{Directory: archive, Manifest: map[string]any{"main": "book/book.tex"}}
	if got := c.altTextPath(); got != sidecar {
		t.Fatalf("sidecar %q, want %q", got, sidecar)
	}
	c.applyAltText()
	if codes := c.diagnosticCodes(); codes.Get("alt.unmatched") != int64(1) {
		t.Fatalf("the ZIP's sidecar was not read: codes %v", codes)
	}
}

// Two figures whose names differ only in case give the warning figures.case_twins instead of
// stopping the export (decision 129, amendment 5).
func TestCaseTwinFiguresWarn(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := diagnostics.LoadProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	image := func(source, asset string) map[string]any {
		return map[string]any{"type": "image", "asset": asset, "source": source}
	}
	nodes := map[string]any{"n-1": map[string]any{"id": "n-1", "content": []any{image("figs/Plot.pdf", "a"), image("img/plot.pdf", "b")}}}
	c := &conversion{diagnostics: diagnostics.New(profile, nil, false), document: map[string]any{"nodes": nodes, "block_order": []any{"n-1"}}}
	c.figureNameDiagnostics()
	if codes := c.diagnosticCodes(); codes.Get("figures.case_twins") != int64(1) {
		t.Fatalf("codes %v", codes)
	}
}

// A paper directory's snapshot leaves out the figure descriptions, the AI review verdicts beside
// them (decision 202) and the model-drafted math meanings (decision 207), so writing any of them
// reruns only the export.
func TestReviewFilesAreLeftOutOfTheSnapshot(t *testing.T) {
	directory := t.TempDir()
	c := &conversion{input: directory}
	files := c.reviewFiles()
	if len(files) != 3 || filepath.Base(files[0]) != "alt.toml" || filepath.Base(files[1]) != "judge.toml" ||
		filepath.Base(files[2]) != "math-meanings.toml" || filepath.Dir(files[0]) != filepath.Dir(files[1]) ||
		filepath.Dir(files[0]) != filepath.Dir(files[2]) {
		t.Fatalf("files = %v", files)
	}
}
