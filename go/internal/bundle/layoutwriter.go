package bundle

import (
	"os"
	"path/filepath"
)

// LayoutWriter stores a layout's pages as part files while they are bound, one page at a time, as
// storeLayout cuts a whole layout: the same chapter spans, the same part budget, the same bytes. A
// book's layout never has to be in memory (a 440-page book's pages were 5 GB of maps).
type LayoutWriter struct {
	directory string
	starts    map[int]bool // the pages a chapter begins on (0-based)
	count     int
	next      int
	pending   []any
	total     int
	first     int // 1-based number of the first pending page
	parts     []partReceipt
}

// PreparedPage is a page in its stored (compact) form with the size it counts for in a part.
type PreparedPage struct {
	page object
	size int
}

// NewLayoutWriter writes the part files of a layout of count pages into directory/layout, cut at the
// pages the chapters begin on (1-based, as storeLayout takes them).
func NewLayoutWriter(directory string, count int, chapters []int64) *LayoutWriter {
	if err := os.MkdirAll(filepath.Join(directory, LayoutDirectory), 0o755); err != nil {
		check(err)
	}
	starts := map[int]bool{}
	for _, chapter := range chapterSpans(count, chapters) {
		starts[chapter.first] = true
	}
	return &LayoutWriter{directory: directory, starts: starts, count: count, first: 1}
}

// Prepare compacts a page and measures it; it may run for several pages at once.
func (w *LayoutWriter) Prepare(page map[string]any) any {
	compacted := codePageGlyphs(pageFromRecord(cloneObject(page)), compactGlyph)
	return PreparedPage{page: compacted, size: len(marshal(compacted))}
}

// Add takes the prepared pages in page order.
func (w *LayoutWriter) Add(prepared any) {
	item, isPage := prepared.(PreparedPage)
	if !isPage {
		fail("expected a prepared page, got %T", prepared)
	}
	if len(w.pending) > 0 && (w.starts[w.next] || w.total+item.size > partBudget) {
		w.flush()
	}
	w.pending = append(w.pending, item.page)
	w.total += item.size
	w.next++
}

func (w *LayoutWriter) flush() {
	if len(w.pending) == 0 {
		return
	}
	w.parts = append(w.parts, writePart(w.directory, w.pending, w.first))
	w.first += len(w.pending)
	w.pending, w.total = nil, 0
}

// Finish writes the last part and returns the reference to the stored layout: layout (its data
// without pages) with its page count and parts. The directory is not in it; AttachLayout adds it.
func (w *LayoutWriter) Finish(layout map[string]any) map[string]any {
	w.flush()
	if w.next != w.count {
		fail("Layout pages stored %d of %d", w.next, w.count)
	}
	return cloneObject(layoutFromRecord(layout).withParts(w.count, w.parts).record())
}

// AttachLayout checks the reference to a stored layout as a bundle read finds it and records the
// directory (holding layout/pages-*.json.gz) its parts are read from.
func AttachLayout(layout map[string]any, directory string) map[string]any {
	return cloneObject(attachLayout(layoutFromRecord(layout), directory).record())
}

// WithoutDirectory is a stored layout's reference as a bundle keeps it, without the directory its
// parts are read from here; a layout held whole is returned as it is.
func WithoutDirectory(layout map[string]any) map[string]any {
	record := layoutFromRecord(layout)
	if record.parts.present {
		record.directory.clear()
	}
	return cloneObject(record.record())
}

// WholeLayout is a layout with its pages in it: a stored layout's parts read and joined (the memory
// the parts exist to spare, for the few readers that need every page at once); any other is returned
// as it is.
func WholeLayout(layout map[string]any) map[string]any {
	record := layoutFromRecord(layout)
	if !record.parts.present {
		return cloneObject(layout)
	}
	pages := make([]any, 0, record.count())
	record.eachPages(func(_ int, part []any) { pages = append(pages, part...) })
	record.directory.clear()
	record.parts.clear()
	record.storage.clear()
	record.pageCount.clear()
	whole := cloneObject(record.record())
	record = layoutFromRecord(whole)
	record.pages.set(pages)
	return record.record()
}
