package browser

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/html"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// A figure's name no longer carries its content, so a changed file is caught against the
// document (PaperImages.verify_files!).
func TestVerifyImageFilesReadsTheDocumentNotTheName(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`)
	original := mediamodel.Encoded([]byte("source pdf"), "application/pdf")
	shown := mediamodel.Encoded(svg, "image/svg+xml")
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": original["sha256"],
		"representations": map[string]any{"original": original, "html": shown, "markdown": shown, "typst": shown}}
	span := map[string]any{"id": "n-0-image", "type": "image", "asset": asset["sha256"], "width_sp": int64(655_360),
		"height_sp": int64(655_360), "source": "figs/plot.pdf"}
	document := map[string]any{
		"block_order": []any{"n-0"},
		"nodes":       map[string]any{"n-0": map[string]any{"id": "n-0", "content": []any{span}}},
		"assets":      map[string]any{"items": map[string]any{fetchString(asset, "sha256"): asset}},
	}
	directory := t.TempDir()
	html.WriteImageFiles("../../..", document, directory)
	verifyImageFiles(readPaper("../../..", document), directory)

	changed := filepath.Join(directory, "figs/plot.svg")
	if err := os.WriteFile(changed, append(svg, ' '), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func() {
		problem := recover()
		if problem == nil {
			t.Fatal("a changed figure file went unnoticed")
		}
		if failure, ok := problem.(stagefail.Failure); !ok || failure.Message != "Linked image file changed: figs/plot.svg" {
			t.Fatalf("recovered %v", problem)
		}
	}()
	verifyImageFiles(readPaper("../../..", document), directory)
}

// A QED mark drawn as a picture (the duck, decision 176) shows its image as an img: the page's images count it,
// as PaperImages.occurrences does (books/0004: "Browser changed paper image count").
func TestImageSpansCountASymbolsImage(t *testing.T) {
	duck := map[string]any{"type": "image", "id": "duck", "asset": "a"}
	document := map[string]any{"block_order": []any{"p"}, "nodes": map[string]any{"p": map[string]any{"id": "p", "type": "paragraph",
		"content": []any{map[string]any{"type": "text", "text": "Done."}, map[string]any{"type": "symbol", "name": "qed", "image": duck},
			map[string]any{"type": "symbol", "name": "qed", "text": "■"}}}}}
	spans := imageSpans(readPaper("../../..", document))
	if len(spans) != 1 || spans[0].id.raw != "duck" {
		t.Fatalf("image spans %v", spans)
	}
}

func TestDisclosureControlAnchors(t *testing.T) {
	doc := pictureDocument(labelledPicture)
	doc["main_block_order"] = doc["block_order"]
	picture := asMap(fetchList(fetchMap(fetchMap(doc, "nodes"), "n-0"), "content")[0])
	want := []string{"main"}
	for _, part := range []string{"plain", "long_description", "description_details"} {
		switch part {
		case "long_description":
			picture[part] = "A line."
			want = append(want, "n-0-image-description", "n-0-image-details", "n-0-image-summary")
		case "description_details":
			picture[part] = "It goes up."
			want = append(want, "n-0-image-more")
		}
		if got := pageAnchors(readPaper("../../..", doc)); !slices.Equal(got, want) {
			t.Errorf("%s: page anchors %v, want %v", part, got, want)
		}
	}
}
