package alttext

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

// pdfAsset encodes a PDF fixture, as a conversion records an included figure.
func pdfAsset(t *testing.T, name string) (string, map[string]any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "figscan", "testdata", name))
	if os.IsNotExist(err) {
		t.Skip("the public copy has no figures of papers")
	}
	if err != nil {
		t.Fatal(err)
	}
	original := mediamodel.Encoded(data, "application/pdf")
	sha := original["sha256"].(string)
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha, "representations": map[string]any{"original": original,
		"html": mediamodel.Encoded([]byte(`<svg xmlns="http://www.w3.org/2000/svg" data-name="`+name+`"/>`), "image/svg+xml")}}
	return sha, asset
}

// photographBytes is a tiny blank PNG, a picture no drawing reader understands.
func photographBytes(t *testing.T) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 8, 8))
	picture.Set(1, 1, color.RGBA{R: 200, G: 100, B: 50, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

// drawingDocument has a drawing of TeX, a second one and a photo.
func drawingDocument(t *testing.T) map[string]any {
	t.Helper()
	tree, treeAsset := pdfAsset(t, "balanced.pdf")
	authored, authoredAsset := pdfAsset(t, "disks.pdf")
	photo, photoAsset := mediaAsset(photographBytes(t))
	span := func(id, asset, source string) map[string]any {
		return map[string]any{"type": "image", "id": id, "asset": asset, "source": source, "width_sp": int64(10), "height_sp": int64(10)}
	}
	paragraph := func(id string, content any) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "children": []any{}, "content": []any{content}}
	}
	return map[string]any{
		"language":    map[string]any{"tag": "en"},
		"assets":      map[string]any{"items": map[string]any{tree: treeAsset, authored: authoredAsset, photo: photoAsset}},
		"block_order": []any{"p1", "p2", "p3"},
		"nodes": map[string]any{
			"p1": paragraph("p1", span("i1", tree, "figures/tree.pdf")),
			"p2": paragraph("p2", span("i2", authored, "figures/authored.pdf")),
			"p3": paragraph("p3", span("i3", photo, "figures/photo.png")),
		},
	}
}

// authorSidecar has the author's own text for the figure authored, and nothing else.
func authorSidecar(t *testing.T) *figdesc.Sidecar {
	t.Helper()
	path := filepath.Join(t.TempDir(), figdesc.FileName)
	if err := authordir.Ensure(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[figs.authored]\nalt = \"My own words.\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sidecar, err := figdesc.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	return sidecar
}

// drawTree is a Drawer that knows one drawing.
func drawTree(figure *figdesc.Figure) (Description, error) {
	if figure.Key != "tree" {
		return Description{}, errors.New("LaTeX drew no picture there")
	}
	return Description{Alt: "A diagram of 2 objects.", Long: "A; B. Arrow: from A to B."}, nil
}

// A drawing that TeX explained gets a draft no model wrote, another figure is reported as not described, the author's text is
// kept, and no describer command is started.
func TestDrawingsDraftOnlyWhatTeXExplained(t *testing.T) {
	document := drawingDocument(t)
	sidecar := authorSidecar(t)
	marker := filepath.Join(t.TempDir(), "describer-started")
	script, count := stub(t, `touch '`+marker+`'`)
	notices := map[string]string{}
	drafter := &Drafter{Root: "../../..", Command: shellCommand(t, script), Today: "2026-12-31", Drawings: drawTree,
		Notify: func(key, outcome string) { notices[key] = outcome }}
	outcome, err := drafter.RunDrawings(document, sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(outcome.Drafted, []string{"tree"}) || len(outcome.Kept) != 1 || outcome.Kept[0] != "authored" ||
		len(outcome.Undescribed) != 1 || outcome.Undescribed[0]["figure"] != "photo" {
		t.Fatalf("outcome %+v", outcome)
	}
	if runs(t, count) != 0 {
		t.Errorf("the describer ran %d times", runs(t, count))
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("the describer left its file: %v", err)
	}
	figure := figdesc.Figures("../../..", document)[0]
	entry := sidecar.Entries["tree"]
	if entry == nil || entry.Alt != "A diagram of 2 objects." || entry.Long != "A; B. Arrow: from A to B." ||
		entry.Details != "" || entry.Model != DrawingModel || entry.Provenance != figdesc.Model ||
		entry.Drafted != "2026-12-31" || entry.SHA256 != figure.SHA256 {
		t.Errorf("tree draft %+v", entry)
	}
	if authored := sidecar.Entries["authored"]; authored == nil || authored.Alt != "My own words." || authored.Provenance != figdesc.Author {
		t.Errorf("author's entry %+v", authored)
	}
	if sidecar.Entries["photo"] != nil {
		t.Error("the photograph got a draft")
	}
	if notices["tree"] != "described: A diagram of 2 objects." || !strings.HasPrefix(notices["photo"], "not described: ") {
		t.Errorf("notices %v", notices)
	}
}

// With a Drawer, a drawing is drafted without the describer and only the others are sent.
func TestDrawingsFirstKeepsADrawingFromTheDescriber(t *testing.T) {
	document := drawingDocument(t)
	sidecar, err := figdesc.Read(filepath.Join(t.TempDir(), figdesc.FileName))
	if err != nil {
		t.Fatal(err)
	}
	script, count := stub(t, `echo "A photograph of a disk."`)
	drafter := &Drafter{Root: "../../..", Command: shellCommand(t, script), Model: "stub", Timeout: 10 * time.Second,
		Today: "2026-12-31", Drawings: drawTree}
	outcome, err := drafter.Run(document, sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if runs(t, count) != 2 {
		t.Fatalf("the describer ran %d times, want twice (every figure but the tree)", runs(t, count))
	}
	if entry := sidecar.Entries["tree"]; entry == nil || entry.Model != DrawingModel || entry.Provenance != figdesc.Model {
		t.Errorf("tree draft %+v", entry)
	}
	if entry := sidecar.Entries["photo"]; entry == nil || entry.Model != "stub" || entry.Alt != "A photograph of a disk." {
		t.Errorf("photo draft %+v", entry)
	}
	if len(outcome.Drafted) != 3 {
		t.Errorf("drafted %v", outcome.Drafted)
	}
}
