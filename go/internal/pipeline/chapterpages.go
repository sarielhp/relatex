package pipeline

import (
	"path/filepath"
	"slices"

	"github.com/sarielhp/relatex/internal/epub"
	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/papersource"
)

// readChapterPages are the pages the reconciled document's parts and chapters begin on, in
// increasing order, from the reconcile stage's papersource.ChapterPagesFile; none when a resumed
// stage from before decision 087 has no such file (the layout is then cut by size alone).
func (c *conversion) readChapterPages() []int64 {
	receipt := c.pipeline.receipt("reconcile")
	outputs, _ := receipt.Get("outputs").(ojson.Object)
	if !outputs.Has(papersource.ChapterPagesFile) {
		return nil
	}
	recorded := c.readStageJSON("reconcile", papersource.ChapterPagesFile)
	if recorded["schema_version"] != papersource.ChapterPagesVersion {
		fail("Unsupported chapter pages schema")
	}
	pages := []int64{}
	for _, value := range fetchList(recorded, "headings") {
		pages = append(pages, fetchInt(asMap(value), "page"))
	}
	slices.Sort(pages)
	return slices.Compact(pages)
}

// readPageList is where each page of the PDF begins in the reading order, from the reconcile
// stage's papersource.PageListFile; none when a resumed stage from before the page list has no
// such file (the package then has no page list).
func (c *conversion) readPageList() []epub.PageMark {
	receipt := c.pipeline.receipt("reconcile")
	outputs, _ := receipt.Get("outputs").(ojson.Object)
	if !outputs.Has(papersource.PageListFile) {
		return nil
	}
	recorded := c.readStageJSON("reconcile", papersource.PageListFile)
	if recorded["schema_version"] != papersource.PageListVersion {
		fail("Unsupported page list schema")
	}
	marks := []epub.PageMark{}
	for _, value := range fetchList(recorded, "pages") {
		entry := asMap(value)
		mark := epub.PageMark{Page: fetchInt(entry, "page"), Label: fetchString(entry, "label"),
			Node: fetchString(entry, "node")}
		// An entry from before the word offset (or with none) carries no text_offset: its
		// page keeps the block marker.
		if offset, ok := entry["text_offset"].(int64); ok {
			mark.TextOffset, mark.Word = offset, fetchString(entry, "word")
		}
		// A page beginning at a descendant element (a formula) marks that element instead.
		if before, ok := entry["before"].(string); ok {
			mark.Before = before
		}
		mark.Split, _ = entry["split"].(bool)
		mark.Float, _ = entry["float"].(bool)
		mark.Inside, _ = entry["inside"].(string)
		marks = append(marks, mark)
	}
	return marks
}

// publishGlyphOwners copies the reconcile stage's glyph owners (glyphowner.File, decision 105) into
// the export beside document.json.gz; a resumed stage from before them, or a build without a glyph
// map, has none.
func (c *conversion) publishGlyphOwners(root string) {
	receipt := c.pipeline.receipt("reconcile")
	outputs, _ := receipt.Get("outputs").(ojson.Object)
	if !outputs.Has(glyphowner.File) {
		return
	}
	copyFile(c.stageArtifact("reconcile", glyphowner.File), filepath.Join(root, glyphowner.File), 0o644)
}

// glyphOwnersDirectory is the directory holding the reconcile stage's glyph owners (glyphowner.File),
// which the typst-source writer reads the pages each display was printed on from; "" when the stage
// has none (publishGlyphOwners).
func (c *conversion) glyphOwnersDirectory() string {
	receipt := c.pipeline.receipt("reconcile")
	outputs, _ := receipt.Get("outputs").(ojson.Object)
	if !outputs.Has(glyphowner.File) {
		return ""
	}
	return filepath.Dir(c.stageArtifact("reconcile", glyphowner.File))
}

// glyphOwnersDigest is the digest of the glyph owners in directory (glyphOwnersDirectory), a
// typst-source input; nil when there are none.
func glyphOwnersDigest(directory string) any {
	if directory == "" {
		return nil
	}
	return fileDigestOrNil(filepath.Join(directory, glyphowner.File))
}
