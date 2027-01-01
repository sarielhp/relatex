package epub

import (
	"testing"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/ojson"
)

// TestPackageLeavesOutFilesNoImgShows: the file of a figure shown as inline SVG (decision 146) and
// every original stay in the export directory but not in the package; a figure an img shows is
// carried.
func TestPackageLeavesOutFilesNoImgShows(t *testing.T) {
	items, content := map[string]any{}, []any{}
	for index, source := range []string{"rendered/a.pdf", "rendered/b.pdf"} {
		original := mediamodel.Encoded([]byte("%PDF "+source), "application/pdf")
		shown := mediamodel.Encoded([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="`+string(rune('1'+index))+`"/>`), "image/svg+xml")
		items[ojson.ToS(original["sha256"])] = map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": original["sha256"],
			"representations": map[string]any{"original": original, "html": shown}}
		content = append(content, map[string]any{"type": "image", "id": "i" + source, "asset": original["sha256"], "source": source})
	}
	document := map[string]any{"block_order": []any{"b"}, "nodes": map[string]any{"b": map[string]any{"id": "b", "content": content}},
		"assets": map[string]any{"items": items}}
	displayed, originals := figures.Plan("../../..", document)
	if len(displayed) != 2 || len(originals) != 2 {
		t.Fatalf("plan %v %v", displayed, originals)
	}
	var shownFile, inlineFile string
	for _, relative := range displayed {
		if shownFile == "" || relative < shownFile {
			inlineFile, shownFile = shownFile, relative
		} else {
			inlineFile = relative
		}
	}
	p := preparePage(`<!DOCTYPE html><html lang="en"><head><title>T</title></head><body><main><p><img src="` + shownFile +
		`" alt="x"/><svg xmlns="http://www.w3.org/2000/svg" data-kind="image" data-src="` + inlineFile + `"><text>y</text></svg></p></main></body></html>`)
	left := unshownFiles("../../..", document, p)
	if left[shownFile] || !left[inlineFile] || len(left) != 3 {
		t.Errorf("left out %v (shown %s, inline %s)", left, shownFile, inlineFile)
	}
}

// TestPackageIncludesSrcset1xCopyInManifest: a 1x downscaled PNG written beside its figure in
// staging and named by srcset is carried into the EPUB manifest and archive, while the source
// original stays out.
func TestPackageIncludesSrcset1xCopyInManifest(t *testing.T) {
	original := mediamodel.Encoded([]byte("orig-png-bytes"), "image/png")
	shown := mediamodel.Encoded([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`), "image/svg+xml")
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": original["sha256"],
		"representations": map[string]any{"original": original, "html": shown}}
	document := map[string]any{
		"block_order": []any{"b"},
		"nodes": map[string]any{"b": map[string]any{"id": "b", "content": []any{
			map[string]any{"type": "image", "id": "i1", "asset": original["sha256"], "source": "figs/box.png"},
		}}},
		"assets": map[string]any{"items": map[string]any{ojson.ToS(original["sha256"]): asset}},
	}
	p := preparePage(`<!DOCTYPE html><html lang="en"><head><title>T</title></head><body><main><p>` +
		`<img src="figs/box.svg" srcset="figs/box-1x.png 1x, figs/box.svg 1.5x" alt="Box"/></p></main></body></html>`)
	left := unshownFiles("../../..", document, p)
	if left["figs/box.svg"] || left["figs/box-1x.png"] || !left["figs/box.png"] {
		t.Fatalf("unexpected unshownFiles %v", left)
	}
}
