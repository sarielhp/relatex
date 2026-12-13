package typstsource

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Page geometry (task T18): the writer used to emit no #set page at all, so every paper was
// set on Typst's default A4 page with 2.5cm margins and 11pt text, whatever LaTeX used:
// letter papers, IEEEtran's two columns and 10pt classes all overflowed or wrapped
// differently, and page counts drifted far from LaTeX's.
//
// What the document model records and what it does not:
//   - Base font size: recorded. Every text span's style carries size_sp; the size the most
//     body characters are set in is the document's normalsize.
//   - Page size, text-block rect (margins), column count and column gutter: NOT recorded in
//     the document (paperdoc.Document has no such fields; the recorded layout record that
//     accompanies it carries only part references). They are recorded in the layout part
//     files beside the bundle (layout/pages-*.json.gz: each page's width/height and its
//     words' boxes), which is the LaTeX product PDF's geometry as the collector measured
//     it. When the layout is available this file derives the page, the text block and the
//     columns from the first part's pages; when it is not (a typed document written
//     directly, a layout without parts), the A4 default below stands for exactly those
//     values. The .tex source is never read for them.
//
// The derivation reads only the first layout part and only its first few pages: the page
// size is page 1's, the text block is the median over body pages of the words' extent
// (percentiles at the top and bottom, so a running head or a page number does not move
// the block), and the columns are read off a coverage profile: at a column gutter almost
// no word box crosses, in a one-column block every x is crossed by about one word per
// line. Title pages are skipped when body pages exist, since a two-column class sets its
// title full-width there. Later layout parts are read only for their float caption
// heads (floatwidth.go), which is what makes a figure* on a later page wide; their
// pages are not held, so a book's whole layout never sits in memory at once.

const (
	defaultPageWidthPt  = 595.28 // A4, Typst's default page
	defaultPageHeightPt = 841.89
	defaultMarginPt     = 70.87 // 2.5cm, Typst's default margin
	defaultTextSizePt   = 11.0  // Typst's default text size
	defaultGutterPt     = 12.0  // used only when two columns are derived but their gutter is not
)

var layoutPartName = regexp.MustCompile(`\Alayout/pages-[0-9]{4,}-[0-9]{4,}\.json\.gz\z`)

// pageSetup is the #set page/#set text the writer emits for one document.
type pageSetup struct {
	width, height    float64 // the page, in points
	left, right, top float64 // margins, in points
	bottom           float64
	columns          int
	gutter           float64 // column gutter, in points (columns > 1 only)
	textSize         float64 // the document's normalsize, in points
	tagsLeft         bool    // LaTeX printed equation numbers at the left margin (eqnumbers.go)
	derived          bool    // the page/margins/columns came from layout pages
	wideHeads        string  // float caption heads LaTeX set across the column gutter, "|Figure 4|" (floatwidth.go)
	headerExpr       string  // the #set page header expression from recorded furniture (furniture.go), "" for none
	footerExpr       string  // the footer expression, likewise
	pitch            float64 // the body text's baseline pitch in points, 0 when not measured
	indent           float64 // the paragraph first-line indent in points, 0 when none
	fallback         bool    // the sanity guard replaced a derived value by its default
}

func defaultPageSetup() pageSetup {
	return pageSetup{width: defaultPageWidthPt, height: defaultPageHeightPt,
		left: defaultMarginPt, right: defaultMarginPt, top: defaultMarginPt, bottom: defaultMarginPt,
		columns: 1, textSize: defaultTextSizePt}
}

// textWidthPt is the width text is set to: the page minus its side margins.
func (s pageSetup) textWidthPt() float64 {
	if s.width <= 0 {
		return textWidthPt
	}
	return s.width - s.left - s.right
}

// columnWidthPt is one column's width (the text width when there is one column).
func (s pageSetup) columnWidthPt() float64 {
	width := s.textWidthPt()
	if s.columns > 1 {
		return (width - s.gutter) / float64(s.columns)
	}
	return width
}

// textWidthPtValue is the exporter"s text width: the derived one when a page setup was
// derived for this document, else the A4 default the writer has always used.
func (e *exporter) textWidthPtValue() float64 {
	if e.page.width > 0 {
		return e.page.textWidthPt()
	}
	return textWidthPt
}

// derivePageSetup builds the document's page setup: the base font size from the document
// model always, the page block from the layout when one is handed over.
func derivePageSetup(document *paperdoc.Document, layoutData layoutData) pageSetup {
	setup := defaultPageSetup()
	if size := documentTextSize(document); size > 0 {
		setup.textSize = size
	}
	if pages := layoutData.first; len(pages) > 0 {
		if derived, ok := pageSetupFromPages(pages); ok {
			derived.textSize = setup.textSize
			body := bodyPages(pages)
			derived.pitch = linePitch(body, derived.textSize)
			derived.indent = paragraphIndent(body, derived.columnLefts())
			derived.wideHeads = wideCaptionHeads(layoutData.heads, derived)
			derived.tagsLeft = tagsOnLeft(pages, derived)
			furniture := furnitureFromPages(pages, derived)
			derived.headerExpr, derived.footerExpr = furniture.bandExpr("head"), furniture.bandExpr("foot")
			return derived
		}
	}
	return setup
}

// documentTextSize is the document's normalsize in points: the style size_sp the most
// text characters are set in (titles are larger, captions and footnotes smaller, and each
// is a minority of the characters). 0 when no span records a size.
func documentTextSize(document *paperdoc.Document) float64 {
	if document == nil {
		return 0
	}
	counts := map[int64]int64{}
	for _, node := range document.Nodes {
		if node != nil {
			addSpanSizes(counts, node.Content)
		}
	}
	if best := modalSizeSP(counts); best > 0 {
		return rubyRound(geometry.SPToBP(float64(best)))
	}
	return 0
}

// addSpanSizes counts, per size_sp, the text characters spans carry at that size.
func addSpanSizes(counts map[int64]int64, spans []*paperdoc.Span) {
	for _, span := range spans {
		if span == nil || span.Type != "text" || span.Style == nil || span.Style.SizeSP == nil || span.Text == nil {
			continue
		}
		counts[*span.Style.SizeSP] += int64(len([]rune(*span.Text)))
	}
}

// modalSizeSP is the size_sp with the most counted characters (the smallest on a tie),
// 0 for none.
func modalSizeSP(counts map[int64]int64) int64 {
	var best int64
	var bestCount int64
	for size, count := range counts {
		if count > bestCount || (count == bestCount && size < best) {
			best, bestCount = size, count
		}
	}
	return best
}

// layoutPage is one layout page's geometry: its size and its words' boxes
// ([x0 y0 x1 y1] in bp, top-left origin, the layout record's coordinates).
type layoutPage struct {
	Width, Height float64
	Boxes         [][4]float64
	Words         []layoutWord // the words with their text (eqnumbers.go reads the tag side off them, furniture.go the head and foot lines)
	Heads         []headLine   // the lines that start with a float caption head (floatwidth.go)
}

type layoutWord struct {
	Boxes [][]float64 `json:"boxes"`
	Text  string      `json:"text"`
	Line  int         `json:"line"`
	// Glyphs are the word's character-to-glyph links; Size is its first glyph's font
	// size in points and MinSize its smallest glyph's (wirePage sets them; 0 when not
	// recorded): furniture.go prints a head at Size and reads a script glyph by MinSize.
	Glyphs  []layoutGlyphLink `json:"characters_to_glyphs"`
	Size    float64           `json:"-"`
	MinSize float64           `json:"-"`
}

// layoutGlyphLink names one glyph of a word; layoutGlyph is a page glyph's id and size.
type layoutGlyphLink struct {
	Glyph string `json:"glyph"`
}

type layoutGlyph struct {
	ID   string  `json:"id"`
	Size float64 `json:"size"`
}

type layoutPageWire struct {
	Width  float64       `json:"width"`
	Height float64       `json:"height"`
	Words  []layoutWord  `json:"words"`
	Glyphs []layoutGlyph `json:"glyphs"`
}

type layoutPartWire struct {
	Pages []layoutPageWire `json:"pages"`
}

// layoutData is what the writer reads from a layout record, in one pass: the first
// part's pages whole (page setup, furniture, equation tags and page 1's words are all
// read off them, exactly as when only that part was read) and every part's float
// caption heads (floatwidth.go), so a figure* or table* on a later page is still read
// as wide. Later parts contribute heads only: their words and boxes are dropped page
// by page, so a book's 309 pages never sit in memory at once.
type layoutData struct {
	first []layoutPage
	heads []headLine
}

// layoutPages reads a layout record once: the inline pages when the layout is held
// whole (they are the first part, and their heads come with them), else the stored
// part files in order (the same names beside a bundle the layout reader accepts) —
// but a later part is read only when the first part derives a two-column setup, the
// only setup whose wide heads are ever read: a one-column book's 300 pages are never
// parsed for caption heads no float can use. An unreadable first part yields no layout
// at all, and the caller falls back to the A4 default: geometry is presentation, and a
// layout that cannot be read must not fail an export that was fine without it. An
// unreadable later part contributes no heads.
func layoutPages(layout map[string]any) layoutData {
	if layout == nil {
		return layoutData{}
	}
	if pages, ok := layout["pages"].([]any); ok && len(pages) > 0 {
		first := layoutPagesFromAny(pages)
		return layoutData{first: first, heads: headsOf(first)}
	}
	parts, ok := layout["parts"].([]any)
	if !ok || len(parts) == 0 {
		return layoutData{}
	}
	directory, _ := layout["directory"].(string)
	if directory == "" {
		return layoutData{}
	}
	var data layoutData
	for index, value := range parts {
		if index > 0 && !twoColumnSetup(data.first) {
			break
		}
		part, ok := readLayoutPart(directory, partFileOf(value))
		if !ok {
			if index == 0 {
				return layoutData{}
			}
			continue
		}
		if index == 0 {
			data.first = part
			data.heads = append(data.heads, headsOf(part)...)
		} else {
			for _, page := range part {
				data.heads = append(data.heads, page.Heads...)
			}
		}
	}
	return data
}

// twoColumnSetup reports whether the first part's pages derive a two-column setup.
func twoColumnSetup(first []layoutPage) bool {
	setup, ok := pageSetupFromPages(first)
	return ok && setup.columns == 2
}

// partFileOf is a part reference's stored file name, "" for anything else.
func partFileOf(value any) string {
	part, _ := value.(map[string]any)
	file, _ := part["file"].(string)
	return file
}

// readLayoutPart reads one stored part file's pages.
func readLayoutPart(directory, file string) ([]layoutPage, bool) {
	if !layoutPartName.MatchString(file) {
		return nil, false
	}
	raw, err := os.Open(filepath.Join(directory, filepath.FromSlash(file)))
	if err != nil {
		return nil, false
	}
	defer func() { _ = raw.Close() }()
	gz, err := gzip.NewReader(raw)
	if err != nil {
		return nil, false
	}
	// Bounded: a part is a budget-cut slice of pages (bundle.layoutparts), and anything
	// far larger is not a part this reader should trust with the heap.
	data, err := io.ReadAll(io.LimitReader(gz, 1<<28))
	if err != nil {
		return nil, false
	}
	var part layoutPartWire
	if json.Unmarshal(data, &part) != nil {
		return nil, false
	}
	pages := make([]layoutPage, 0, len(part.Pages))
	for _, page := range part.Pages {
		pages = append(pages, wirePage(page))
	}
	return pages, true
}

// headsOf is every caption head line among pages.
func headsOf(pages []layoutPage) []headLine {
	heads := []headLine{}
	for _, page := range pages {
		heads = append(heads, page.Heads...)
	}
	return heads
}

func wirePage(page layoutPageWire) layoutPage {
	sizes := make(map[string]float64, len(page.Glyphs))
	for _, glyph := range page.Glyphs {
		sizes[glyph.ID] = glyph.Size
	}
	for index := range page.Words {
		word := &page.Words[index]
		for at, link := range word.Glyphs {
			size := sizes[link.Glyph]
			if at == 0 {
				word.Size, word.MinSize = size, size
			} else if size > 0 && (word.MinSize == 0 || size < word.MinSize) {
				word.MinSize = size
			}
		}
	}
	out := layoutPage{Width: page.Width, Height: page.Height}
	for _, word := range page.Words {
		for _, box := range word.Boxes {
			if len(box) == 4 {
				out.Boxes = append(out.Boxes, [4]float64{box[0], box[1], box[2], box[3]})
			}
		}
	}
	out.Words = page.Words
	out.Heads = captionHeadLines(page.Words)
	return out
}

func layoutPagesFromAny(pages []any) []layoutPage {
	out := make([]layoutPage, 0, len(pages))
	for _, value := range pages {
		page, _ := value.(map[string]any)
		if page == nil {
			continue
		}
		wire := layoutPageWire{Width: num(layoutW(page, "width")), Height: num(layoutW(page, "height"))}
		if glyphs, ok := page["glyphs"].([]any); ok {
			for _, glyphValue := range glyphs {
				if glyph, _ := glyphValue.(map[string]any); glyph != nil {
					id, _ := glyph["id"].(string)
					wire.Glyphs = append(wire.Glyphs, layoutGlyph{ID: id, Size: num(glyph["size"])})
				}
			}
		}
		if words, ok := page["words"].([]any); ok {
			for _, wordValue := range words {
				if word, _ := wordValue.(map[string]any); word != nil {
					wire.Words = append(wire.Words, wordFromAny(word))
				}
			}
		}
		out = append(out, wirePage(wire))
	}
	return out
}

// wordFromAny is one stored word's boxes as floats.
func wordFromAny(word map[string]any) layoutWord {
	out := layoutWord{Line: int(num(word["line"]))}
	out.Text, _ = word["text"].(string)
	if links, ok := word["characters_to_glyphs"].([]any); ok {
		for _, linkValue := range links {
			if link, _ := linkValue.(map[string]any); link != nil {
				glyph, _ := link["glyph"].(string)
				out.Glyphs = append(out.Glyphs, layoutGlyphLink{Glyph: glyph})
			}
		}
	}
	if boxes, ok := word["boxes"].([]any); ok {
		for _, boxValue := range boxes {
			if row := boxRow(boxValue); row != nil {
				out.Boxes = append(out.Boxes, row)
			}
		}
	}
	return out
}

// boxRow is one stored box (four corners) as floats, nil for anything else.
func boxRow(value any) []float64 {
	box, ok := value.([]any)
	if !ok {
		return nil
	}
	row := make([]float64, 0, len(box))
	for _, corner := range box {
		row = append(row, num(corner))
	}
	return row
}

func layoutW(m map[string]any, key string) any { return m[key] }

// num is a JSON number as a float64 (encoding/json into any gives float64; stored
// records decoded by the bundle reader may give int64).
func num(value any) float64 {
	switch typed := value.(type) {
	case float64:
		return typed
	case int64:
		return float64(typed)
	case int:
		return float64(typed)
	case json.Number:
		number, _ := typed.Float64()
		return number
	}
	return 0
}

// bodyPages is the derivation's page sample: the full pages among the first six,
// skipping the first when a later page is full (a title page sets its matter
// full-width even in a two-column class). A sparse page (a short paper's last page)
// holds few words in the middle of the block and would pull the extent in, so full
// means at least half the median page's word boxes. Half the median, not half the
// fullest: one dense table page (papers6/0744's sixth, with twice the words of its
// neighbours) must not make every body page "sparse" and leave the derivation reading
// that page alone. At most five pages are read across, which is ample for an extent
// and a coverage profile and keeps a long part cheap.
func bodyPages(pages []layoutPage) []layoutPage {
	considered := pages[:min(len(pages), 6)]
	counts := []float64{}
	for _, page := range considered {
		if page.Width == pages[0].Width && len(page.Boxes) > 0 {
			counts = append(counts, float64(len(page.Boxes)))
		}
	}
	threshold := median(counts) / 2
	full := []int{}
	for index, page := range considered {
		if page.Width == pages[0].Width && threshold > 0 && float64(len(page.Boxes)) >= threshold {
			full = append(full, index)
		}
	}
	if len(full) > 1 && full[0] == 0 {
		full = full[1:]
	}
	body := make([]layoutPage, 0, len(full))
	for _, index := range full {
		body = append(body, considered[index])
	}
	return body
}

// blockExtent collects the sample pages' word boxes with each page's x extent: the
// median extent over pages is the text block's sides, and the boxes feed the column
// coverage profile and the top/bottom percentiles.
func blockExtent(body []layoutPage, width float64) (minsX, maxsX, ys0, ys1 []float64) {
	for _, page := range body {
		if len(page.Boxes) == 0 || page.Width != width {
			continue
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, box := range page.Boxes {
			lo = min(lo, box[0])
			hi = max(hi, box[2])
			ys0 = append(ys0, box[1])
			ys1 = append(ys1, box[3])
		}
		if !math.IsInf(lo, 1) {
			minsX = append(minsX, lo)
			maxsX = append(maxsX, hi)
		}
	}
	return minsX, maxsX, ys0, ys1
}

// pageSetupFromPages derives the page block from layout pages. It needs at least one
// page with words; the size is the first page's (a turned page later in the part does
// not change the paper's page).
func pageSetupFromPages(pages []layoutPage) (pageSetup, bool) {
	if len(pages) == 0 || pages[0].Width <= 0 || pages[0].Height <= 0 {
		return pageSetup{}, false
	}
	body := bodyPages(pages)
	minsX, maxsX, ys0, ys1 := blockExtent(body, pages[0].Width)
	if len(minsX) == 0 {
		return pageSetup{}, false
	}
	left := median(minsX)
	right := median(maxsX)
	textWidth := right - left
	if textWidth <= 0 {
		return pageSetup{}, false
	}
	// The block's top and bottom: percentiles, so a running head above the block and a
	// page number below it (a few words a page) do not stretch it.
	top := percentile(ys0, 0.02)
	bottomEdge := percentile(ys1, 0.98)
	if textWidth < pages[0].Width*0.4 {
		return pageSetup{}, false
	}
	setup := pageSetup{width: pages[0].Width, height: pages[0].Height,
		left: left, right: pages[0].Width - right,
		top: top, bottom: pages[0].Height - bottomEdge,
		columns: 1, textSize: defaultTextSizePt, derived: true}
	// A percentile margin outside the plausible band means the sampled pages could not
	// show the block's edge (a one-page paper's title page is the usual cause): fall
	// back to the side margin, which the same pages do show, for the top, and to the
	// top for the bottom.
	if setup.top < 12 || setup.top > pages[0].Height*0.13 {
		setup.top = math.Min(math.Max(left, 18), 140)
	}
	if setup.bottom < 12 || setup.bottom > pages[0].Height*0.22 {
		setup.bottom = setup.top
	}
	if gutter, centre, ok := columnGutter(body, left, textWidth); ok {
		// The gutter must sit near the middle for equal columns: a dip at a quarter of
		// the width is a wide unbreakable word's gap, not a column boundary.
		if centre > 0.3 && centre < 0.7 {
			setup.columns = 2
			setup.gutter = gutter
		}
	}
	setup = sanePageSetup(setup)
	return setup, true
}

// Sanity limits for a derived page block (a measurement from a few pages can be thrown off
// by a title page, a landscape table or a one-line page). Slide-sized pages are exempt.
const (
	minDerivedMarginPt = 30.0
	minTextWidthRatio  = 0.45
	maxTextWidthRatio  = 0.9 // two-column classes on A4 set 0.85-0.88 of the page width
	maxMarginRatio     = 2.0
)

// slideSized is a small landscape page (a Beamer or a hand-made slide): its text block is
// a few lines, not a body, and its margins are small by design.
func slideSized(width, height float64) bool {
	return width < 500 && width > height
}

// sanePageSetup applies the sanity guard to a derived setup. A slide-sized page is set in
// one column with symmetric margins (the smaller side, as the words' extent on a few
// sparse pages overstates one side). Any other page whose margins are under 30pt, whose text
// width is outside 0.45-0.9 of the page width, or whose side margins differ by more than
// 2x, falls back to the default margins (the page size, which comes from the page itself, and the
// columns, which come from the gutter, stay); a single margin under 30pt falls back to the
// default alone.
func sanePageSetup(setup pageSetup) pageSetup {
	if slideSized(setup.width, setup.height) {
		side := math.Min(setup.left, setup.right)
		setup.left, setup.right = side, side
		setup.columns, setup.gutter = 1, 0
		return setup
	}
	ratio := setup.textWidthPt() / setup.width
	low, high := math.Min(setup.left, setup.right), math.Max(setup.left, setup.right)
	if ratio < minTextWidthRatio || ratio > maxTextWidthRatio || high > maxMarginRatio*low {
		setup.left, setup.right = defaultMarginPt, defaultMarginPt
		setup.fallback = true
	}
	if setup.left < minDerivedMarginPt {
		setup.left = defaultMarginPt
		setup.fallback = true
	}
	if setup.right < minDerivedMarginPt {
		setup.right = defaultMarginPt
		setup.fallback = true
	}
	if setup.top < minDerivedMarginPt {
		setup.top = defaultMarginPt
		setup.fallback = true
	}
	if setup.bottom < minDerivedMarginPt {
		setup.bottom = defaultMarginPt
		setup.fallback = true
	}
	return setup
}

// minColumnWords is the fewest word boxes a body page holds for a two-column reading: a
// slide or a title page holds a few dozen words, and its sparse profile dips everywhere.
const minColumnWords = 150

// pageDip is one body page's least-crossed x (from the block's left edge) in the middle
// half of the text width, and that bucket's coverage against the page's median there.
type pageDip struct {
	at    int
	ratio float64
	page  layoutPage
}

// columnGutter reads a two-column gutter off the words' x-coverage profile over the text
// width, page by page: at a gutter almost nothing crosses but a wide float's caption, so
// the page's least-crossed bucket (smoothed over 5pt) sits under a fifth of its median
// coverage in the middle half; in a one-column block every x is crossed by about one word
// per line and the least bucket stays near the median. Pages are judged one by one and the
// lower quartile decides, because a wide float or a landscape-table page crosses the
// gutter on a page of its own and would hide it in a pooled profile (papers5/1187,
// papers6/0740, papers/0209). The gutter's width is read from the columns' edges around
// the dip on the pages that show it; the centre is returned as a fraction of the text
// width.
func columnGutter(body []layoutPage, left, textWidth float64) (gutterPt, centre float64, ok bool) {
	width := int(math.Round(textWidth))
	if width < 60 {
		return 0, 0, false
	}
	dips := []pageDip{}
	for _, page := range body {
		if len(page.Boxes) >= minColumnWords {
			dips = append(dips, pageDipOf(page, left, width))
		}
	}
	ratios := make([]float64, 0, len(dips))
	for _, dip := range dips {
		ratios = append(ratios, dip.ratio)
	}
	if len(ratios) == 0 || percentile(ratios, 0.25) > 0.2 {
		return 0, 0, false
	}
	boxes := [][4]float64{}
	ats := []float64{}
	for _, dip := range dips {
		if dip.ratio <= 0.2 {
			boxes = append(boxes, dip.page.Boxes...)
			ats = append(ats, float64(dip.at))
		}
	}
	at := median(ats)
	if edge, fraction, found := gutterEdges(boxes, left+at, left, textWidth); found {
		return edge, fraction, true
	}
	return defaultGutterPt, at / textWidth, true
}

// pageDipOf is the page's least-crossed bucket in the middle half and its ratio to the
// median coverage there (2 when the page has no coverage in the middle).
func pageDipOf(page layoutPage, left float64, width int) pageDip {
	smooth := coverageProfile(page.Boxes, left, width)
	lo, hi := width/4, width*3/4
	middle := make([]float64, 0, hi-lo)
	least := lo
	for x := lo; x <= hi; x++ {
		middle = append(middle, smooth[x])
		if smooth[x] < smooth[least] {
			least = x
		}
	}
	medianCoverage := median(middle)
	if medianCoverage <= 0 {
		return pageDip{at: least, ratio: 2, page: page}
	}
	return pageDip{at: least, ratio: smooth[least] / medianCoverage, page: page}
}

// coverageProfile is the words' x-coverage over the text width (1pt buckets from the
// block's left edge), smoothed over 5pt so one word's edge does not spike a bucket.
func coverageProfile(boxes [][4]float64, left float64, width int) []float64 {
	coverage := make([]int, width+1)
	for _, box := range boxes {
		x0 := max(int(math.Floor(box[0]-left)), 0)
		x1 := min(int(math.Ceil(box[2]-left)), width)
		for x := x0; x < x1; x++ {
			coverage[x]++
		}
	}
	smooth := make([]float64, len(coverage))
	for x := range coverage {
		total, count := 0.0, 0
		for k := x - 2; k <= x+2; k++ {
			if k >= 0 && k < len(coverage) {
				total += float64(coverage[k])
				count++
			}
		}
		smooth[x] = total / float64(count)
	}
	return smooth
}

// gutterEdges is the gutter's width from the columns' edges themselves: the rightmost
// word box wholly left of the dip and the leftmost wholly right of it (a wide float's
// caption crosses the dip and is on neither side). The dip run alone understates the
// gutter by the smoothing window and the ink slack at both edges.
func gutterEdges(boxes [][4]float64, centre, left, textWidth float64) (gutterPt, fraction float64, found bool) {
	leftEdge, rightEdge := math.Inf(-1), math.Inf(1)
	for _, box := range boxes {
		if box[2] <= centre+2 {
			leftEdge = max(leftEdge, box[2])
		}
		if box[0] >= centre-2 {
			rightEdge = min(rightEdge, box[0])
		}
	}
	if math.IsInf(leftEdge, -1) || math.IsInf(rightEdge, 1) || rightEdge <= leftEdge {
		return 0, 0, false
	}
	gutterPt = math.Min(36, math.Max(10, rightEdge-leftEdge))
	return gutterPt, (leftEdge+rightEdge)/2/textWidth - left/textWidth, true
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64{}, values...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

// percentile is a sorted copy's p-quantile (nearest rank); p in [0, 1].
func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64{}, values...)
	sort.Float64s(sorted)
	index := int(p * float64(len(sorted)-1))
	return sorted[index]
}

// pageLines are the #set page (and, for two columns, #set columns) lines for the setup.
// Recorded page furniture (furniture.go) rides on the #set page line as header/footer.
func (s pageSetup) pageLines() []string {
	margin := "(left: " + formatPoints(s.left) + ", right: " + formatPoints(s.right) +
		", top: " + formatPoints(s.top) + ", bottom: " + formatPoints(s.bottom) + ")"
	args := ", margin: " + margin + ", columns: " + itoa(s.columns)
	if s.headerExpr != "" {
		args += ", header: " + s.headerExpr
	}
	if s.footerExpr != "" {
		args += ", footer: " + s.footerExpr
	}
	line := "#set page(width: " + formatPoints(s.width) + ", height: " + formatPoints(s.height) + args + ")"
	lines := []string{line}
	if s.columns > 1 {
		lines = append(lines, "#set columns(gutter: "+formatPoints(s.gutter)+")")
	}
	return lines
}

func itoa(number int) string {
	if number == 0 {
		return "0"
	}
	digits := []byte{}
	for number > 0 {
		digits = append([]byte{byte('0' + number%10)}, digits...)
		number /= 10
	}
	return string(digits)
}

// textSizeLine is the #set text the setup carries: the document's language when known,
// its normalsize always.
func (s pageSetup) textLine(languagePresent bool, languageSource, languageTag string) string {
	args := []string{}
	if languagePresent && languageSource != "default" {
		args = append(args, typstLanguage(languageTag))
	}
	if s.textSize > 0 {
		args = append(args, "size: "+formatPoints(s.textSize))
	}
	if len(args) == 0 {
		return ""
	}
	return "#set text(" + strings.Join(args, ", ") + ")"
}

// miniContainerWidth is the width mini panels pack into: the column width in a two-column
// setup (a column float's panels would overflow the column at the full text width), else
// the text width.
func (e *exporter) miniContainerWidth() float64 {
	if e.page.columns > 1 && !e.wideNow {
		return e.page.columnWidthPt()
	}
	return e.textWidthPtValue()
}
