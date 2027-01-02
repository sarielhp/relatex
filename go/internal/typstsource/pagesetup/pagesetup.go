// Package pagesetup derives the Typst page geometry, line metrics, page furniture and
// equation-number side from the document model and its recorded layout pages, and writes
// the page setup lines.
package pagesetup

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/text"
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

// TextWidthPt is the default A4 page's text width (595.276pt with 2.5cm margins), used
// for a document with no derived page setup (pagesetup.go). An image LaTeX set wider
// than the containing width (width=\textwidth of a wider class, a wide float) would run
// into the Typst margin; it is set to the containing block's width instead, as LaTeX set
// it to \linewidth.
const TextWidthPt = 453.54

// FormulaSpread is how much wider than LaTeX Typst sets a long formula on average.
const FormulaSpread = 1.05

// Default page geometry and text size in points.
const (
	DefaultPageWidthPt  = 595.28 // A4, Typst's default page
	defaultPageHeightPt = 841.89
	DefaultMarginPt     = 70.87 // 2.5cm, Typst's default margin
	DefaultTextSizePt   = 11.0  // Typst's default text size
	defaultGutterPt     = 12.0  // used only when two columns are derived but their gutter is not
)

var layoutPartName = regexp.MustCompile(`\Alayout/pages-[0-9]{4,}-[0-9]{4,}\.json\.gz\z`)

// PageSetup is the #set page/#set text the writer emits for one document.
type PageSetup struct {
	Width, Height    float64 // the page, in points
	Left, Right, Top float64 // margins, in points (Left is inside and Right outside when TwoSided)
	Bottom           float64
	TwoSided         bool // odd/even pages have different side margins: inside/outside
	Columns          int
	Tail             Tail          // the last part of a two-column paper that is set in one column, none for most
	Gutter           float64       // column gutter, in points (columns > 1 only)
	TextSize         float64       // the document's normalsize, in points
	Ink              string        // the colour of most of the text, "" for black: the whole document is set in it
	TagsLeft         bool          // LaTeX printed equation numbers at the left margin (eqnumbers.go)
	Derived          bool          // the page/margins/columns came from layout pages
	HalfColumn       bool          // a sparse two-column article inferred from its left column alone (halfColumnBlock)
	WideHeads        string        // float caption heads LaTeX set across the column gutter, "|Figure 4|" (floatwidth.go)
	ColumnHeads      string        // the caption head lines set inside one column, compact, one a line (floatwidth.go)
	LeftHeads        string        // those of ColumnHeads set left of the gutter, likewise (floatwidth.go)
	RightHeads       string        // those set right of the gutter, likewise
	steadySides      bool          // most sampled pages have the block's sides (SetupFromPages)
	headerExpr       string        // the #set header expression from recorded furniture (furniture.go), "" for none
	footerExpr       string        // the footer expression, likewise
	FolioOffset      int           // the printed page number less the page's place in the document, as the head or foot prints it
	MainHeading      string        // the heading that opens the page numbered 1 behind a front matter, "" for none (mainmatter.go)
	restartBlock     string        // the block that opens the pages numbered under a prefix, "" for none (restart.go)
	restartPrefix    string        // that prefix
	headsLeft        *HeadsLeftOut // the recorded heads and feet that the two do not print (furnleft.go)
	Heads            *HeadNames    // the names of headings that the heads print and their header and footer (furnheads.go), nil for none
	Pitch            float64       // the body text's baseline pitch in points, 0 when not measured
	Indent           float64       // the paragraph first-line indent in points, 0 when none
	ParSkip          *float64      // the room TeX adds between paragraphs in points, nil where none is recorded
	Fallback         bool          // the sanity guard replaced a derived value by its default
	Note             string        // what main.typ says of a page set otherwise than LaTeX's (onecolumn), "" for none
	// Printed is the print PDF's pages each node's glyphs are on (core.Ctx.BrokenInPrint); nil when the
	// build recorded none.
	Printed *PrintedPages
}

func defaultPageSetup() PageSetup {
	return PageSetup{Width: DefaultPageWidthPt, Height: defaultPageHeightPt,
		Left: DefaultMarginPt, Right: DefaultMarginPt, Top: DefaultMarginPt, Bottom: DefaultMarginPt,
		Columns: 1, TextSize: DefaultTextSizePt}
}

// TextWidthPt is the width text is set to: the page minus its side margins.
func (s PageSetup) TextWidthPt() float64 {
	if s.Width <= 0 {
		return TextWidthPt
	}
	return s.Width - s.Left - s.Right
}

// ColumnWidthPt is one column's width (the text width when there is one column).
func (s PageSetup) ColumnWidthPt() float64 {
	width := s.TextWidthPt()
	if s.Columns > 1 {
		return (width - s.Gutter) / float64(s.Columns)
	}
	return width
}

// TextWidthOrDefault is the text width: the derived one when a page setup was derived for
// this document, else the A4 default the writer has always used.
func (s PageSetup) TextWidthOrDefault() float64 {
	if s.Width > 0 {
		return s.TextWidthPt()
	}
	return TextWidthPt
}

// DerivePageSetup builds the document's page setup: the base font size from the document
// model always, the page block from the layout when one is handed over.
func DerivePageSetup(document *paperdoc.Document, data LayoutData) PageSetup {
	setup := defaultPageSetup()
	var pg *paperdoc.PageGeometry
	if document != nil {
		pg = document.PageGeometry
	}
	hasDocSize := false
	if size := DocumentTextSize(document); size > 0 {
		setup.TextSize = size
		hasDocSize = true
	}
	if len(data.First) > 0 {
		// The recorded head and foot lines are no part of the text block (furnrecord.go).
		rows := documentDecorations(document)
		record := furnRecordOf(rows)
		styles := furnStylesOf(rows)
		pageNumbers := documentPageNumbers(document)
		mainStart := mainMatterStartWithNumbers(record, pageNumbers)
		pages := []LayoutPage{}
		limit := bodyWindow
		if first, ok := layoutFirstPage(data, mainStart); ok && SlideSized(first.Width, first.Height) {
			limit = 0 // a slide deck's column is its whole deck's median (see bodyPages)
		}
		data.eachPage(mainStart, limit, func(page LayoutPage) bool { pages = append(pages, page); return false })
		body := furnBodyPages(pages, furnRecordedPages(pages, record, styles))
		if derived, ok := SetupFromPages(body); ok {
			derived.TextSize = setup.TextSize
			derived.Pitch = LinePitch(body, derived.TextSize)
			derived.Indent = paragraphIndent(body, derived)
			derived = data.withPrintedTagSide(applyTeXGeometry(derived, pg, true, hasDocSize), mainStart)
			derived.WideHeads = WideCaptionHeads(data.Heads, derived)
			derived.ColumnHeads = ColumnCaptionHeads(data.Heads, derived)
			derived.LeftHeads, derived.RightHeads = SideCaptionHeads(data.Heads, derived)
			addRecordedFurniture(&derived, data, pages, mainStart, document, pageNumbers)
			return derived
		}
		// No page block could be derived (a short body, a layout with too little
		// geometry): the recorded words still show the equation tag side, read off their
		// own line starts, so both the plain and the book render paths get it here.
		setup.TagsLeft = TagsLeftInPages(pages)
		setup = applyTeXGeometry(setup, pg, false, hasDocSize)
		if record != nil {
			addRecordedFurniture(&setup, data, pages, mainStart, document, pageNumbers)
		}
		return setup
	}
	return applyTeXGeometry(setup, pg, false, hasDocSize)
}

// addRecordedFurniture sets the head and foot lines read from the layout pages on the setup.
func addRecordedFurniture(setup *PageSetup, data LayoutData, pages []LayoutPage, mainStart int,
	document *paperdoc.Document, pageNumbers map[int64]string) {
	rows, headings := documentDecorations(document), furnHeadings(document, data.Printed)
	record, styles := furnRecordOf(rows), furnStylesOf(rows)
	furnPages := beforeRestart(furniturePages(data.First, pages, mainStart, record != nil), document, data.Printed, pageNumbers)
	read := func(furnPages []LayoutPage, mark func([]LayoutPage, []map[string][]furnLine)) furnPattern {
		furniture := furnitureFromPagesWithNumbers(furnPages, *setup, furnRecordedPages(furnPages, record, styles), furnRecordLastPage(record), pageNumbers, mark)
		if record != nil {
			furniture = furniture.heldToRecord(record)
		}
		return furniture
	}
	furniture := read(furnPages, nil)
	setup.headerExpr, setup.footerExpr = furniture.bandExpr("head"), furniture.bandExpr("foot")
	setup.FolioOffset = furniture.offset
	defer func() {
		countFromMain(setup, document, data.Printed)
		countFromRestart(setup, document, data.Printed)
	}()
	if record == nil {
		return
	}
	setup.headsLeft = furniture.leftOut(record, pageNumbers, nil)
	if SlideSized(setup.Width, setup.Height) {
		return
	}
	if names := furnNamingOf(headings, record, pageNumbers); names != nil {
		named := read(names.sample(data), func(sampled []LayoutPage, perPage []map[string][]furnLine) { names.markLines(sampled, perPage, rows) })
		if setup.Heads = names.heads(named); setup.Heads != nil {
			setup.Heads.left = named.leftOut(record, pageNumbers, names)
		}
	}
}

// DocumentTextSize is the document's normalsize in points: the style size_sp the most
// text characters are set in (titles are larger, captions and footnotes smaller, and each
// is a minority of the characters). 0 when no span records a size.
func DocumentTextSize(document *paperdoc.Document) float64 {
	if document == nil {
		return 0
	}
	counts := map[int64]int64{}
	for _, node := range document.Nodes {
		if node != nil {
			AddSpanSizes(counts, node.Content)
		}
	}
	if best := ModalSizeSP(counts); best > 0 {
		return text.RubyRound(geometry.SPToBP(float64(best)))
	}
	return 0
}

// AddSpanSizes counts, per size_sp, the text characters spans carry at that size.
func AddSpanSizes(counts map[int64]int64, spans []*paperdoc.Span) {
	for _, span := range spans {
		if span == nil || span.Type != "text" || span.Style == nil || span.Style.SizeSP == nil || span.Text == nil {
			continue
		}
		counts[*span.Style.SizeSP] += int64(len([]rune(*span.Text)))
	}
}

// ModalSizeSP is the size_sp with the most counted characters (the smallest on a tie),
// 0 for none.
func ModalSizeSP(counts map[int64]int64) int64 {
	var best int64
	var bestCount int64
	for size, count := range counts {
		if count > bestCount || (count == bestCount && size < best) {
			best, bestCount = size, count
		}
	}
	return best
}

// LayoutPage is one layout page's geometry: its size and its words' boxes
// ([x0 y0 x1 y1] in bp, top-left origin, the layout record's coordinates). Number is the
// physical page number, 0 when absent (readers fall back to the page's position).
type LayoutPage struct {
	Width, Height float64
	Number        int
	Boxes         [][4]float64
	Words         []LayoutWord // the words with their text (eqnumbers.go reads the tag side off them, furniture.go the head and foot lines)
	Heads         []headLine   // the lines that start with a float caption head (floatwidth.go)
}

// LayoutWord is one recorded layout word: its boxes, text, line and glyph links.
type LayoutWord struct {
	Boxes [][]float64 `json:"boxes"`
	Text  string      `json:"text"`
	Line  int         `json:"line"`
	// Glyphs are the word's character-to-glyph links; Size is its first glyph's font
	// size in points and MinSize its smallest glyph's (WirePage sets them; 0 when not
	// recorded): furniture.go prints a head at Size and reads a script glyph by MinSize.
	Glyphs  []layoutGlyphLink `json:"characters_to_glyphs"`
	Size    float64           `json:"-"`
	MinSize float64           `json:"-"`
}

// layoutGlyphLink names one glyph of a word; layoutGlyph is a page glyph's id, size and
// text. WirePage copies the glyph's size and text onto the link (PrintedParts reads them).
type layoutGlyphLink struct {
	Glyph string `json:"glyph"`
	size  float64
	text  string
	// baseline is the glyph's recorded baseline y (raised is smaller), x its recorded origin; ok when recorded.
	baseline   float64
	x          float64
	baselineOK bool
}

type layoutGlyph struct {
	ID   string  `json:"id"`
	Size float64 `json:"size"`
	Text string  `json:"text"`
	// Baseline is the recorded baseline point (x, y).
	Baseline []float64 `json:"baseline"`
}

// LayoutPageWire is one layout page as stored in a part file.
type LayoutPageWire struct {
	Width  float64       `json:"width"`
	Height float64       `json:"height"`
	Words  []LayoutWord  `json:"words"`
	Glyphs []layoutGlyph `json:"glyphs"`
}

type layoutPartWire struct {
	Pages []LayoutPageWire `json:"pages"`
}

// LayoutData is what the writer reads from a layout record, in one pass: the first
// part's pages whole and every part's float caption heads (floatwidth.go), so a figure*
// or table* on a later page is still read as wide. Later parts contribute heads only:
// their words and boxes are dropped page by page, so a book's 309 pages never sit in
// memory at once; eachPage reads the body part files one at a time when needed.
type LayoutData struct {
	First []LayoutPage
	Heads []headLine
	// Printed is where the nodes are printed, as in PageSetup; nil when the build recorded none.
	Printed *PrintedPages
	// directory and parts locate the stored part files; nil parts for an inline layout.
	directory string
	parts     []any
}

// LayoutPages reads a layout record once: the inline pages when the layout is held
// whole (they are the first part, and their heads come with them), else the stored
// part files in order (the same names beside a bundle the layout reader accepts) —
// but a later part is read only when the first part derives a two-column setup, the
// only setup whose wide heads are ever read: a one-column book's 300 pages are never
// parsed for caption heads no float can use. An unreadable first part yields no layout
// at all, and the caller falls back to the A4 default: geometry is presentation, and a
// layout that cannot be read must not fail an export that was fine without it. An
// unreadable later part contributes no heads.
func LayoutPages(layout map[string]any) LayoutData {
	if layout == nil {
		return LayoutData{}
	}
	if pages, ok := layout["pages"].([]any); ok && len(pages) > 0 {
		first := layoutPagesFromAny(pages)
		return LayoutData{First: first, Heads: headsOf(first)}
	}
	parts, ok := layout["parts"].([]any)
	if !ok || len(parts) == 0 {
		return LayoutData{}
	}
	directory, _ := layout["directory"].(string)
	if directory == "" {
		return LayoutData{}
	}
	data := LayoutData{directory: directory, parts: parts}
	for index, value := range parts {
		if index > 0 && !twoColumnSetup(data.First) {
			break
		}
		part, ok := readLayoutPart(directory, partFileOf(value))
		if !ok {
			if index == 0 {
				return LayoutData{}
			}
			continue
		}
		if index == 0 {
			data.First = part
			data.Heads = append(data.Heads, headsOf(part)...)
		} else {
			for _, page := range part {
				data.Heads = append(data.Heads, page.Heads...)
			}
		}
	}
	return data
}

// twoColumnSetup reports whether the first part's pages derive a two-column setup.
func twoColumnSetup(first []LayoutPage) bool {
	setup, ok := SetupFromPages(first)
	return ok && setup.Columns == 2
}

// partFileOf is a part reference's stored file name, "" for anything else.
func partFileOf(value any) string {
	part, _ := value.(map[string]any)
	file, _ := part["file"].(string)
	return file
}

// readLayoutPart reads one stored part file's pages.
func readLayoutPart(directory, file string) ([]LayoutPage, bool) {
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
	pages := make([]LayoutPage, 0, len(part.Pages))
	for _, page := range part.Pages {
		pages = append(pages, WirePage(page))
	}
	return pages, true
}

// pageNumberOf is a page's 1-based physical number, its position in the slice when it
// carries none.
func pageNumberOf(page LayoutPage, index int) int {
	if page.Number > 0 {
		return page.Number
	}
	return index + 1
}

// headsOf is every caption head line among pages.
func headsOf(pages []LayoutPage) []headLine {
	heads := []headLine{}
	for _, page := range pages {
		heads = append(heads, page.Heads...)
	}
	return heads
}

// WirePage applies a recorded page's glyph sizes and builds its boxes and caption heads.
func WirePage(page LayoutPageWire) LayoutPage {
	glyphs := make(map[string]layoutGlyph, len(page.Glyphs))
	for _, glyph := range page.Glyphs {
		glyphs[glyph.ID] = glyph
	}
	for index := range page.Words {
		word := &page.Words[index]
		for at, link := range word.Glyphs {
			size := glyphs[link.Glyph].Size
			word.Glyphs[at].size, word.Glyphs[at].text = size, glyphs[link.Glyph].Text
			if baseline := glyphs[link.Glyph].Baseline; len(baseline) == 2 {
				word.Glyphs[at].x, word.Glyphs[at].baseline, word.Glyphs[at].baselineOK = baseline[0], baseline[1], true
			}
			if at == 0 {
				word.Size, word.MinSize = size, size
			} else if size > 0 && (word.MinSize == 0 || size < word.MinSize) {
				word.MinSize = size
			}
		}
	}
	out := LayoutPage{Width: page.Width, Height: page.Height}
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

func layoutPagesFromAny(pages []any) []LayoutPage {
	out := make([]LayoutPage, 0, len(pages))
	for _, value := range pages {
		page, _ := value.(map[string]any)
		if page == nil {
			continue
		}
		wire := LayoutPageWire{Width: num(layoutW(page, "width")), Height: num(layoutW(page, "height"))}
		if glyphs, ok := page["glyphs"].([]any); ok {
			for _, glyphValue := range glyphs {
				if glyph, _ := glyphValue.(map[string]any); glyph != nil {
					id, _ := glyph["id"].(string)
					text, _ := glyph["text"].(string)
					wire.Glyphs = append(wire.Glyphs, layoutGlyph{ID: id, Size: num(glyph["size"]), Text: text,
						Baseline: baselineOf(glyph["baseline"])})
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
		out = append(out, WirePage(wire))
	}
	return out
}

// wordFromAny is one stored word's boxes as floats.
func wordFromAny(word map[string]any) LayoutWord {
	out := LayoutWord{Line: int(num(word["line"]))}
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
