package synctexout

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/sourcemap"
)

// spPerBP is WordSynctex::SP_PER_BP, divided at run time as Ruby does.
var spPerBP = spPerTeXPoint / (bigPoints / texPoints)

var spPerTeXPoint, bigPoints, texPoints = 65_536.0, 72.0, 72.27

// placed is WordSynctex::PLACED: source map 2 precisions whose first column is placed.
var placed = []string{"exact", "macro", "math"}

// wordSynctex is WordSynctex: measured PDF word boxes with honest native source hints.
// Inferred character spans remain in JSON; they are never relabelled as native columns.
type wordSynctex struct {
	pages                      []sourcemap.Page
	words                      []sourcemap.Word
	tags                       []string
	tagOf                      map[string]int
	mapped, unmapped, boxCount int64
	// inputName is the name an Input record gives a source file.
	inputName func(name string) string
}

// newWordSynctex reads the source map's own pages, else the layout's (decoded with its pages then).
func newWordSynctex(layout *bundle.PageGeometry, sourceMap *sourcemap.Map) *wordSynctex {
	pages, found := sourceMap.Pages, sourceMap.HasPages
	if !found && layout != nil {
		if !layout.HasPages {
			lookupFail(fmt.Sprintf("key not found: %q", "pages"))
		}
		pages, found = layout.Pages, true
	}
	if !found {
		fail("Word SyncTeX has no pages")
	}
	if layout != nil && layout.PDFSHA256 != sourceMap.PDFSHA256 {
		fail("Word SyncTeX PDF bindings differ")
	}
	w := &wordSynctex{pages: pages, words: sourceMap.Words, tagOf: map[string]int{},
		inputName: func(name string) string { return "sources/" + name }}
	referenced := map[string]bool{}
	for _, word := range sourceMap.Words {
		for _, origin := range word.Origins {
			referenced[origin.File] = true
		}
	}
	for name := range sourceMap.SourceFiles {
		if referenced[name] {
			w.tags = append(w.tags, name)
		}
	}
	slices.Sort(w.tags)
	for index, name := range w.tags {
		w.tagOf[name] = index + 1
	}
	return w
}

func (w *wordSynctex) generate() *SynctexFile {
	records := [][]byte{[]byte("SyncTeX Version:1\n")}
	for _, name := range w.tags {
		records = append(records, fmt.Appendf(nil, "Input:%d:%s\n", w.tagOf[name], w.inputName(name)))
	}
	for _, line := range []string{"Output:pdf\n", "Magnification:1000\n", "Unit:1\n", "X Offset:0\n", "Y Offset:0\n", "Content:\n"} {
		records = append(records, []byte(line))
	}
	count := 0
	for _, page := range w.pages {
		pageRecords := w.pageRecords(page)
		records = append(records, pageRecords...)
		for _, line := range pageRecords {
			if !strings.HasPrefix(string(line), "x") && !strings.HasPrefix(string(line), "Input:") {
				count++
			}
		}
	}
	if w.mapped == 0 {
		fail("Word SyncTeX has no source-linked boxes")
	}
	for _, line := range []string{"!0\n", "Postamble:\n", fmt.Sprintf("Count:%d\n", count+1), "!0\n", "Post scriptum:\n"} {
		records = append(records, []byte(line))
	}
	return NewSynctexFile(synctexAnchors(records))
}

// coordinate is (Float(value) * SP_PER_BP).round.
func coordinate(value float64) int64 {
	return int64(math.Round(value * spPerBP))
}

func (w *wordSynctex) pageRecords(page sourcemap.Page) [][]byte {
	if len(w.tags) == 0 {
		fail("Word SyncTeX has no source file catalog")
	}
	tag := w.tagOf[w.tags[0]]
	height := coordinate(page.Height)
	number := strconv.FormatInt(page.Number, 10)
	records := [][]byte{[]byte("!0\n"), []byte("{" + number + "\n"),
		fmt.Appendf(nil, "[%d,1:0,%d:%d,%d,0\n", tag, height, coordinate(page.Width), height)}
	for index := range w.words {
		if w.words[index].Page == page.Number {
			records = append(records, w.wordRecords(&w.words[index])...)
		}
	}
	return append(records, []byte("]\n"), []byte("!0\n"), []byte("}"+number+"\n"))
}

func (w *wordSynctex) wordRecords(word *sourcemap.Word) [][]byte {
	if len(word.Letters) == 0 {
		return w.boxRecords(word, word.Boxes, word.Origins)
	}
	records := [][]byte{}
	for _, letter := range word.Letters {
		records = append(records, w.boxRecords(word, letter.Boxes, letter.Origins)...)
	}
	if len(records) == 0 {
		w.unmapped++
	} else {
		w.mapped++
	}
	return records
}

// boxRecords are the records of one word, or of one letter of it (boxes and origins are the letter's):
// the shape's boxes, one per usable origin, on the word's baseline.
func (w *wordSynctex) boxRecords(word *sourcemap.Word, boxes [][]float64, shapeOrigins []sourcemap.Origin) [][]byte {
	origins := []sourcemap.Origin{}
	for _, origin := range shapeOrigins {
		if _, known := w.tagOf[origin.File]; known && origin.Line > 0 {
			origins = append(origins, origin)
		}
	}
	if len(origins) == 0 {
		if len(word.Letters) == 0 {
			w.unmapped++
		}
		return nil
	}
	if len(word.Letters) == 0 {
		w.mapped++
	}
	records := [][]byte{}
	for _, origin := range origins {
		link := w.link(origin)
		for _, bounds := range boxes {
			x0, y0, x1, y1 := orderedBox(bounds)
			baseline := clamp(word.Baseline, y0, y1)
			w.boxCount++
			// Conventional inverse lookup indexes full horizontal boxes. A void h record alone
			// can resolve to the enclosing page's source instead.
			records = append(records, fmt.Appendf(nil, "(%s:%d,%d:%d,%d,%d\n", link, coordinate(x0), coordinate(baseline),
				coordinate(x1-x0), coordinate(baseline-y0), coordinate(y1-baseline)))
			if strings.Count(link, ",") == 2 {
				records = append(records, columnMarkers(link, coordinate(x0), coordinate(x0)+coordinate(x1-x0), coordinate(baseline))...)
			}
			records = append(records, []byte(")\n"))
		}
	}
	return records
}

// orderedBox is Geometry.box on a decoded box: four finite numbers, x0 <= x1 and y0 <= y1.
func orderedBox(bounds []float64) (x0, y0, x1, y1 float64) {
	if len(bounds) != 4 {
		fail("Invalid geometry vector")
	}
	for _, value := range bounds {
		if math.IsInf(value, 0) || math.IsNaN(value) {
			fail("Nonfinite geometry coordinate")
		}
	}
	if !(bounds[0] <= bounds[2] && bounds[1] <= bounds[3]) {
		fail("Reversed geometry box")
	}
	return bounds[0], bounds[1], bounds[2], bounds[3]
}

// columnMarkers are the math records inside a word box that carry its source column. A reader's
// inverse lookup answers with the node nearest the point, and a box boundary has no column but a
// math record has; markers one unit inside each edge are nearer than a boundary to every point of the
// box, so any click in the word finds the column.
func columnMarkers(link string, left, right, baseline int64) [][]byte {
	if right-left <= 4 {
		return nil
	}
	return [][]byte{fmt.Appendf(nil, "$%s:%d,%d\n", link, left+1, baseline), fmt.Appendf(nil, "$%s:%d,%d\n", link, right-1, baseline)}
}

// clamp is baseline.last.clamp(y0, y1); a word without a baseline (nil) fails.
func clamp(baseline []float64, low, high float64) float64 {
	if baseline == nil {
		lookupFail(fmt.Sprintf("key not found: %q", "baseline"))
	}
	if len(baseline) == 0 {
		fail("comparison failed")
	}
	return math.Min(math.Max(baseline[len(baseline)-1], low), high)
}

// link is a record's source: the tag, the line and, when known, the column: the native hint's (source
// map 1), else for a placed precision the origin's first character.
func (w *wordSynctex) link(origin sourcemap.Origin) string {
	tag := w.tagOf[origin.File]
	column := int64(0)
	switch {
	case origin.NativeHint != nil && origin.NativeHint.Column != nil:
		column = *origin.NativeHint.Column
	case origin.NativeColumn != nil:
		column = *origin.NativeColumn
	}
	if slices.Contains(placed, origin.Precision) && column == 0 {
		if origin.Characters == nil {
			lookupFail(fmt.Sprintf("key not found: %q", "characters"))
		}
		if len(origin.Characters) == 0 {
			lookupFail("index 0 outside of array bounds: 0...0")
		}
		column = origin.Characters[0] + 1
	}
	line := origin.Line
	if origin.NativeHint != nil && origin.NativeHint.Line != nil {
		line = *origin.NativeHint.Line
	}
	link := strconv.Itoa(tag) + "," + strconv.FormatInt(line, 10)
	if column > 0 {
		link += "," + strconv.FormatInt(column, 10)
	}
	return link
}
