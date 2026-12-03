package sourcemap

// Map is a source map 2 as its readers use it, decoded once (Decode) where it enters a reader: the PDF it
// binds, its page sizes, its source files and its words. Decoding converts types only; what a reader needs
// checked (a reversed box, a missing baseline) it checks where it reads it.
type Map struct {
	// PDFSHA256 is the digest of the PDF the map binds.
	PDFSHA256 string
	// HasPages is whether the map carries its own page sizes (Pages, possibly none).
	HasPages bool
	Pages    []Page
	// SourceFiles are the source files by name, each with its SHA-256.
	SourceFiles map[string]string
	Words       []Word
}

// Page is one page's number and size in bp, of a source map or a layout.
type Page struct {
	Number        int64
	Width, Height float64
}

// Word is one PDF word: its page, boxes, baseline origin and the sources it comes from.
type Word struct {
	ID   string
	Page int64
	Text string
	// Boxes are [x0, y0, x1, y1] as written; a reader checks their order where it reads them.
	Boxes [][]float64
	// Baseline is the word's baseline point; nil when the word has none.
	Baseline []float64
	Origins  []Origin
	// Letters are the word's glyphs, each with its own boxes and origins; nil when the word has none
	// (only math words matched token by token have them).
	Letters []Letter
}

// Letter is one glyph of a math word.
type Letter struct {
	Text    string
	Boxes   [][]float64
	Origins []Origin
}

// Origin is one source place of a word or letter.
type Origin struct {
	File string
	Line int64
	// EndLine is the last line of a span over several lines; nil when it is one line.
	EndLine   *int64
	Precision string
	// Characters are the line-relative character range [first, last]; nil when the origin has none.
	Characters []int64
	// NativeHint and NativeColumn are the source map 1 native SyncTeX hints; nil when absent.
	NativeHint   *NativeHint
	NativeColumn *int64
}

// NativeHint is a native SyncTeX line and column hint; a field is nil when absent.
type NativeHint struct {
	Line, Column *int64
}
