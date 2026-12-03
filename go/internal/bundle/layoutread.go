package bundle

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/sourcemap"
	"github.com/sarielhp/relatex/internal/zgzip"
)

// partName is the only name a part file may have: no other path is read beside a bundle.
var partName = regexp.MustCompile(`\Alayout/pages-[0-9]{4,}-[0-9]{4,}\.json\.gz\z`)

// Stored reports whether the layout is a reference to its part files.
func Stored(layout map[string]any) bool {
	return readField[[]any](layout, "parts").present
}

// LayoutPageCount is the number of pages of a layout, whole or stored.
func LayoutPageCount(layout map[string]any) int {
	return layoutFromRecord(layout).count()
}

// PageGeometry is the PDF digest and, when requested, each page's number and size.
type PageGeometry struct {
	PDFSHA256 string
	HasPages  bool
	Pages     []sourcemap.Page
}

// DecodePageGeometry projects page geometry, reading stored layouts one part at a time.
func DecodePageGeometry(layout map[string]any, withPages bool) *PageGeometry {
	if layout == nil {
		return nil
	}
	record := layoutFromRecord(layout)
	result := &PageGeometry{PDFSHA256: record.pdfSHA256.required(), HasPages: withPages}
	if withPages {
		result.Pages = []sourcemap.Page{}
		record.eachPages(func(_ int, pages []any) {
			result.Pages = append(result.Pages, sourceMapValue(sourcemap.DecodePages(pages))...)
		})
	}
	return result
}

// EachLayoutPages calls visit with detached pages and the zero-based index of the first.
// A stored layout is read, checked and expanded one part at a time.
func EachLayoutPages(layout map[string]any, visit func(first int, pages []any)) {
	record := layoutFromRecord(layout)
	if !record.parts.present {
		visit(0, cloneArray(record.pages.required()))
		return
	}
	record.eachPages(visit)
}

func (l layoutRecord) eachPages(visit func(first int, pages []any)) {
	if !l.parts.present {
		visit(0, l.pages.required())
		return
	}
	directory := l.directory.required()
	for _, value := range l.parts.required() {
		part := partFromRecord(value)
		visit(int(part.first.required())-1, loadPart(directory, part))
	}
}

// attachLayout checks the part cover and sets the directory from which parts are read.
func attachLayout(layout layoutRecord, directory string) layoutRecord {
	if !layout.parts.present {
		return layout
	}
	if layout.directory.present || layout.storage.raw != storedVersion {
		fail("Unsupported layout storage")
	}
	if layout.pages.present {
		fail("Layout stored both whole and in parts")
	}
	next := int64(1)
	for _, value := range layout.parts.required() {
		part := partFromRecord(value)
		first, last := part.first.required(), part.last.required()
		if first != next || last < first || !partName.MatchString(part.file.required()) {
			fail("Layout parts do not cover the pages in order")
		}
		checkSourceMap(sourcemap.ValidateDigest(part.sha256.requireValue()))
		next = last + 1
	}
	if next-1 != layout.pageCount.required() || next == 1 {
		fail("Layout parts do not cover the pages in order")
	}
	layout.directory.set(directory)
	return layout
}

// readPartFile is a part file's bytes as stored, checked against its reference.
func readPartFile(directory string, part partReference) []byte {
	name := part.file.required()
	path := filepath.Join(directory, filepath.FromSlash(name))
	info, err := os.Stat(path)
	check(err)
	if info.Size() > maxBytes || info.Size() != part.bytes.required() {
		fail("Layout part size differs: %s", name)
	}
	data, err := os.ReadFile(path)
	check(err)
	if hexSum(data) != part.sha256.requireValue() {
		fail("Layout part hash differs: %s", name)
	}
	return data
}

// loadPart is a part's pages, whole: read, checked, expanded (decision 085).
func loadPart(directory string, part partReference) []any {
	expanded, err := zgzip.Decompress(readPartFile(directory, part), maxBytes)
	if err != nil {
		panic(bundleError{err})
	}
	if int64(len(expanded)) != part.expandedBytes.required() {
		fail("Layout part size differs: %s", part.file.required())
	}
	parsed, err := canonjson.Decode(bytes.NewReader(expanded))
	if err != nil {
		panic(bundleError{err})
	}
	first, last, name := part.first.required(), part.last.required(), part.file.required()
	pages := decodePartPages(parsed, first, last, name)
	if int64(len(pages)) != last-first+1 {
		fail("Layout part page count differs: %s", name)
	}
	return pages
}
