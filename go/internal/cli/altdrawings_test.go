package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/papersource"
)

// drawingAsset is a document asset; its bytes do not matter, the words come from LaTeX.
func drawingAsset() (string, map[string]any) {
	original := mediamodel.Encoded([]byte("%PDF-1.5 a drawing\n"), "application/pdf")
	sha := original["sha256"].(string)
	return sha, map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha, "representations": map[string]any{"original": original,
		"html": mediamodel.Encoded([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "image/svg+xml")}}
}

// drawingPaper has a diagram on line 4.
const drawingPaper = `\documentclass{article}
\usepackage{tikz}
\begin{document}
\begin{tikzpicture} \node (a) {$A$}; \node (b) at (2,0) {$B$}; \draw[->] (a) -- node[above] {$f$} (b); \end{tikzpicture}
\end{document}
`

// needsLaTeX skips a test that runs LuaLaTeX where there is none.
func needsLaTeX(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("runs LuaLaTeX")
	}
	if _, err := exec.LookPath(papersource.DefaultEngine()); err != nil {
		t.Skip("lualatex not available: " + err.Error())
	}
}

// drawingPhotoAsset encodes a tiny PNG, a picture no drawing reader understands.
func drawingPhotoAsset(t *testing.T) (string, map[string]any) {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 8, 8))
	picture.Set(1, 1, color.RGBA{R: 200, G: 100, B: 50, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	original := mediamodel.Encoded(encoded.Bytes(), "image/png")
	sha := original["sha256"].(string)
	return sha, map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha, "representations": map[string]any{"original": original}}
}

// drawingProduct writes a paper and a conversion product with a TikZ diagram and a photo.
func drawingProduct(t *testing.T) (paper, product string) {
	t.Helper()
	paper, product = t.TempDir(), t.TempDir()
	tree, treeAsset := drawingAsset()
	photo, photoAsset := drawingPhotoAsset(t)
	document := mathDocumentFixture(t, transposeY)
	nodes := document["nodes"].(map[string]any)
	paragraph := nodes[mathNodeID(1)].(map[string]any)
	delete(nodes, mathNodeID(2))
	paragraph["children"] = []any{}
	paragraph["content"] = []any{
		map[string]any{"type": "image", "id": mathNodeID(100), "asset": tree, "source": "rendered/" + tree + ".pdf", "source_file": "main.tex", "source_line": int64(4),
			"width_sp": int64(10), "height_sp": int64(10)},
		map[string]any{"type": "image", "id": mathNodeID(101), "asset": photo, "source": "figures/photo.png",
			"width_sp": int64(10), "height_sp": int64(10)},
	}
	document["assets"] = map[string]any{"status": "source_verified", "items": map[string]any{tree: treeAsset, photo: photoAsset}}
	bundle.Write(repositoryRoot(t), filepath.Join(product, "document.json.gz"),
		map[string]any{"document": document, "source_map": map[string]any{"source_files": map[string]any{"main.tex": texDigest(t, paper, drawingPaper)}}})
	keepSources(t, paper, product, drawingPaper)
	return paper, product
}

// keepSources writes what a conversion keeps of a paper in the project cache.
func keepSources(t *testing.T, paper, product, text string) {
	t.Helper()
	projects := t.TempDir()
	t.Setenv("RELATEX_PROJECTS_DIR", projects)
	attempt := filepath.Join(projects, "p1", "w", "c-1")
	files := filepath.Join(attempt, "layers", "01-input", "input", "files")
	if err := os.MkdirAll(files, 0o755); err != nil {
		t.Fatal(err)
	}
	record, err := json.Marshal(map[string]any{"product": realpath(product), "main": "main.tex", "input": realpath(paper)})
	if err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string][]byte{filepath.Join(attempt, "run.json"): record, filepath.Join(files, "main.tex"): []byte(text)} {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// describerCommand is a program that would leave a file if it were started.
func describerCommand(t *testing.T, marker string) []string {
	t.Helper()
	directory := t.TempDir()
	script := filepath.Join(directory, "describer")
	text := "#!/bin/sh\ntouch '" + filepath.ToSlash(marker) + "'\necho started\n"
	if err := os.WriteFile(script, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		return []string{script}
	}
	for _, name := range []string{"sh.exe", filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "sh.exe")} {
		if path, err := exec.LookPath(name); err == nil {
			return []string{path, script}
		}
	}
	t.Skip("no working sh to run the describer")
	return nil
}

// setAltGlobalConfig writes the global configuration for a test.
func setAltGlobalConfig(t *testing.T, alt map[string]any) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	directory := filepath.Join(base, "relatex")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"alt_text": alt})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "config.jsonc"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// alt draft --drawings describes the diagram without a describer setting or approval, prints one
// line a figure and the next step, and starts no describer program.
func TestAltDraftDrawingsDescribesWithoutADescriber(t *testing.T) {
	needsLaTeX(t)
	paper, product := drawingProduct(t)
	marker := filepath.Join(t.TempDir(), "describer-ran")
	setAltGlobalConfig(t, map[string]any{"command": describerCommand(t, marker), "uploads": true})
	status, stdout, stderr := run(t, "alt", "draft", paper, "--output", product, "--drawings")
	if status != 0 {
		t.Fatalf("status %d, stderr %s", status, stderr)
	}
	for _, want := range []string{"figure fig-1: described: A diagram of 2 objects, joined by 1 arrow: A; B.", "figure photo: not described: "} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	for _, want := range []string{"drafted: fig-1", "not_described: 1 entry", "next: relatex alt review"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("the describer left its file: %v", err)
	}
	sidecar, err := figdesc.Read(filepath.Join(paper, figdesc.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if entry := sidecar.Entries["fig-1"]; entry == nil || entry.Alt != "A diagram of 2 objects, joined by 1 arrow: A; B." ||
		entry.Long != "The objects: A; B. Arrow: f, from A to B." ||
		entry.Model != "relatex (no AI)" || entry.Provenance != figdesc.Model || entry.Drafted == "" {
		t.Errorf("tree entry %+v", entry)
	}
	if sidecar.Entries["photo"] != nil {
		t.Error("the photograph got a draft")
	}
	if sidecar.Approval.Upload {
		t.Error("a drawing draft recorded an upload approval")
	}
}

// With alt_text.drawings_first true, alt draft describes the diagram itself and sends only the photograph.
func TestAltDraftDrawingsFirstSkipsTheDescriberForDrawings(t *testing.T) {
	needsLaTeX(t)
	quietMessages(t)
	setAltGlobalConfig(t, map[string]any{"command": []any{"false"}, "uploads": false, "drawings_first": true})
	paper, product := drawingProduct(t)
	report := commandResult("alt", "draft", paper, "--output", product)
	if drafted := ojson.Plain(report.Get("drafted")).([]any); len(drafted) != 1 || drafted[0] != "fig-1" {
		t.Errorf("drafted %v", report.Get("drafted"))
	}
	failed, _ := report.Get("failed").([]any)
	if len(failed) != 1 || ojson.Plain(failed[0]).(map[string]any)["figure"] != "photo" {
		t.Errorf("failed %v", report.Get("failed"))
	}
	sidecar, err := figdesc.Read(filepath.Join(paper, figdesc.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if entry := sidecar.Entries["fig-1"]; entry == nil || entry.Model != "relatex (no AI)" {
		t.Errorf("tree entry %+v", entry)
	}
	if sidecar.Entries["photo"] != nil {
		t.Error("the photograph was drafted by a failed describer")
	}
}

// Without the sources the conversion kept nothing is described, and the message says what to do.
func TestAltDraftDrawingsWantsTheKeptSources(t *testing.T) {
	paper, product := drawingProduct(t)
	t.Setenv("RELATEX_PROJECTS_DIR", t.TempDir())
	status, _, stderr := run(t, "alt", "draft", paper, "--output", product, "--drawings")
	if status == 0 || !strings.Contains(stderr, "convert the paper again") {
		t.Errorf("status %d, %s", status, stderr)
	}
}

// The description is that of the converted paper, whatever its folder holds now.
func TestAltDraftDrawingsReadsTheKeptSources(t *testing.T) {
	needsLaTeX(t)
	paper, product := drawingProduct(t)
	changed := strings.Replace(drawingPaper, "[->]", "[<-]", 1)
	if err := os.WriteFile(filepath.Join(paper, "main.tex"), []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	status, _, stderr := run(t, "alt", "draft", paper, "--output", product, "--drawings")
	sidecar, err := figdesc.Read(filepath.Join(paper, figdesc.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if entry := sidecar.Entries["fig-1"]; status != 0 || entry == nil || !strings.Contains(entry.Long, "from A to B") {
		t.Errorf("status %d, entry %+v, %s", status, entry, stderr)
	}
}

// The kept sources of a conversion with another main file are not those of the product, though both read the same folder.
func TestAltDraftDrawingsKnowsTheMainFile(t *testing.T) {
	paper, product := drawingProduct(t)
	place := altPlace{root: repositoryRoot(t), directory: paper, output: product}
	if sources := place.keptSources(); sources.main != "main.tex" {
		t.Errorf("main file %q", sources.main)
	}
	if err := os.WriteFile(filepath.Join(product, "provenance.json"), []byte(`{"main": "second.tex"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	status, _, stderr := run(t, "alt", "draft", paper, "--output", product, "--drawings")
	if status == 0 || !strings.Contains(stderr, "convert the paper again") {
		t.Errorf("status %d, %s", status, stderr)
	}
}

// A style file shared between papers must be the one the conversion read, and as it was then.
func TestAltDraftDrawingsKnowsTheSharedFiles(t *testing.T) {
	first, second, own, attempt := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	lists := filepath.Join(attempt, "layers", "02-engine", "source-probe-1", "control", "output")
	if err := os.MkdirAll(lists, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, text string) string {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	old, other := write(filepath.Join(first, "edges.sty"), "a"), write(filepath.Join(second, "edges.sty"), "b")
	write(filepath.Join(lists, "main.fls"), "PWD /\nINPUT "+old+"\nINPUT edges.cfg\n")
	now := write(filepath.Join(own, "now.fls"), "INPUT "+other+"\nINPUT "+filepath.Join(own, "main.tex")+"\n")
	same := write(filepath.Join(own, "same.fls"), "INPUT "+old+"\n")
	later, before := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	outside := outsideFiles(attempt, "main.tex")
	if why := (kept{converted: later, outside: outside}).changedSince(same, own); why != "" {
		t.Errorf("the same file: %s", why)
	}
	if why := (kept{converted: later, outside: outside}).changedSince(now, own); !strings.Contains(why, "now LaTeX finds "+other) {
		t.Errorf("another folder: %q", why)
	}
	if why := (kept{converted: before, outside: outside}).changedSince(same, own); !strings.Contains(why, "newer than the conversion") {
		t.Errorf("an edited file: %q", why)
	}
}
