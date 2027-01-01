package html

import (
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

func writeImageFilesMap(root string, document map[string]any, directory string) {
	displayed, originals := figures.Plan(root, document)
	for _, span := range append(figures.Occurrences(root, document), figures.NoticeImages(document)...) {
		digest, _ := figures.Identity(document, span)
		relative, named := displayed[digest]
		if !named {
			continue
		}
		data, _ := figures.Displayed(document, span)
		writeOnce(filepath.Join(directory, relative), data)
	}
	writeOriginals(document, directory, originals)
	small := planSmallRasters(root, document)
	for _, key := range small.order {
		entry := small.items[key]
		writeOnce(filepath.Join(directory, entry.path), entry.data)
	}
}

// writeOriginals is PaperImages.write_originals!: a figure's original (a source PDF, a cropped
// JPEG) is kept beside what the HTML displays.
func writeOriginals(document map[string]any, directory string, originals map[string]string) {
	assets := fetchMap(document, "assets")
	items, _ := assets["items"].(map[string]any)
	for _, source := range figures.Originals(document) {
		relative, named := originals[source.Digest]
		if !named {
			continue
		}
		asset := asMap(items[source.Asset])
		figure := mediamodel.NewMediaAsset(asset)
		writeOnce(filepath.Join(directory, relative), figure.Bytes(figure.Representation("original", nil)))
	}
}

func writeOnce(path string, data []byte) {
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fail("%v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fail("%v", err)
	}
}

// WritePreviewScript writes preview.js, the reference previews of the reading page, beside it.
// root is the repository root, where lib/relatex/preview.js is read.
func WritePreviewScript(directory, root string) {
	script, err := os.ReadFile(filepath.Join(root, "lib", "relatex", "preview.js"))
	if err != nil {
		fail("%v", err)
	}
	if err := os.WriteFile(filepath.Join(directory, "preview.js"), script, 0o644); err != nil {
		fail("%v", err)
	}
}
