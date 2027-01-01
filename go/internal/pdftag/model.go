package pdftag

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The model as route 2 reads it: the document's nodes from document.json.gz and the painted
// glyphs of every page from the layout parts.

// contentItem is one item of a block's content.
type contentItem struct {
	Type            string          `json:"type"`
	Image           *contentItem    `json:"image"` // a QED mark's image (decision 176)
	Text            string          `json:"text"`
	LineBreak       bool            `json:"line_break"` // a forced break ends the line behind it
	Node            string          `json:"node"`
	Target          string          `json:"target"` // the note a note_reference calls, what a reference leads to
	Label           string          `json:"label"`  // a reference's
	Page            any             `json:"page"`   // set for a reference that prints a page
	Lang            string          `json:"lang"`
	ID              string          `json:"id"`
	Source          string          `json:"source"`
	Asset           string          `json:"asset"` // the file an image shows, by its SHA-256 (picturesource.go)
	Alt             string          `json:"alt"`
	LongDescription string          `json:"long_description"`
	Decorative      bool            `json:"decorative"`
	ExternalLink    string          `json:"external_link"` // the link an image sits in (the ORCID logo): the link names it
	Grid            *tableGrid      `json:"grid"`
	WidthSp         float64         `json:"width_sp"`
	HeightSp        float64         `json:"height_sp"`
	Entry           int             `json:"bibliography_entry"` // the bibliography entry the text belongs to, from 1
	CitationLink    int             `json:"citation_link"`      // the link that a printed citation is, by its id, from 1
	Placement       *imagePlacement `json:"placement"`          // how TeX set an included graphic
	Style           struct {
		Shape  string `json:"shape"`
		Font   int64  `json:"font_id"`
		SizeSP int64  `json:"size_sp"`
	} `json:"style"`
}

// imagePlacement is an included graphic as graphicx set it: the matrix from the source's box to the page, and
// that box. Without clip the whole box is painted, whatever part of it TeX typeset (trim, viewport, bb).
type imagePlacement struct {
	Matrix    []float64 `json:"matrix"`
	SourceBox []float64 `json:"source_box_bp"`
	Clip      bool      `json:"clip"`
	Page      int       `json:"page"` // of a source PDF, from 1
}

// tableGrid is a table's cells as the model holds them; raw is the whole grid, which the table
// layout reads for its header cells (decision 131).
type tableGrid struct {
	Cells           []tableCell      `json:"cells"`
	NativeFragments []nativeFragment `json:"native_fragments"`
	raw             json.RawMessage
}

// UnmarshalJSON reads the grid's cells and keeps the whole grid.
func (g *tableGrid) UnmarshalJSON(data []byte) error {
	type cells tableGrid
	if err := json.Unmarshal(data, (*cells)(g)); err != nil {
		return err
	}
	g.raw = append(g.raw[:0], data...)
	return nil
}

// tableCell is one cell of a table grid.
type tableCell struct {
	ID         string        `json:"id"`
	Row        int           `json:"row"`
	Column     int           `json:"column"`
	Role       string        `json:"role"`
	Colspan    int           `json:"colspan"`
	Rowspan    int           `json:"rowspan"`
	Content    []contentItem `json:"content"`
	Children   []string      `json:"children"`
	SourceCell *int          `json:"source_cell"` // the native cell that set it, as the fragments name it
}

// authorTeX is a formula's TeX as its author wrote it, with the status decision 064 gave it.
type authorTeX struct {
	Status string `json:"status"`
	Text   string `json:"text"`
}

// formulaTeXField is a formula's TeX written from its MathML (decision 141).
type formulaTeXField struct {
	Text        string `json:"text"`
	Environment string `json:"environment"`
}

// programLine is the left edge of a line's words.
type programLine struct {
	IndentSP int64 `json:"indent_sp"`
}

// node is a node of the document tree.
type node struct {
	ID           string           `json:"id"`
	Type         string           `json:"type"`
	Children     []string         `json:"children"`
	Content      []contentItem    `json:"content"`
	ProgramLines []programLine    `json:"program_lines"` // where TeX set the lines of an algorithm's paragraph (programsteps.go)
	MathML       string           `json:"mathml"`
	TeX          *authorTeX       `json:"tex"`
	FormulaTeX   *formulaTeXField `json:"formula_tex"` // the TeX written from the MathML that round-trips (decision 141)
	Semantics    struct {
		Level        int    `json:"level"`
		Kind         string `json:"kind"`
		Runin        bool   `json:"runin"`
		TitleSpans   int    `json:"title_spans"` // a run-in heading's title: its paragraph's first spans
		HeadingParts *struct {
			Prefix    string `json:"prefix"`
			Number    string `json:"number"`
			Separator string `json:"separator"`
			Title     string `json:"title"`
		} `json:"heading_parts"`
		// What the node numbers and calls itself (linknames.go).
		Counter       *string `json:"counter"`
		Title         *string `json:"title"`
		PrintedNumber *string `json:"printed_number"`
		NoteKind      string  `json:"note_kind"`
		// What names a float's images (figurename.go).
		PrintedHead  *string `json:"printed_head"`
		CaptionParts *struct {
			Head string `json:"head"`
		} `json:"caption_parts"`
		Panels []struct {
			Caption string   `json:"caption"`
			Images  []string `json:"images"`
		} `json:"panels"`
	} `json:"semantics"`
	Alt             string      `json:"alt"`
	LongDescription string      `json:"long_description"`
	Decorative      bool        `json:"decorative"`
	Labels          []noteLabel `json:"labels"` // a note's number, typeset at the start of its block
	Number          *string     `json:"number"` // a note's number
	// ItemLabel is where a list item's label ends in its first block (decision 214).
	ItemLabel *struct {
		Spans      int `json:"spans"`
		Characters int `json:"characters"`
	} `json:"item_label"`
	Tag *string `json:"tag"` // a formula row's printed number
}

// noteLabel is a note's number: the block that typesets it, the math node when it is set as a formula,
// and its text.
type noteLabel struct {
	Block string `json:"block"`
	Math  string `json:"math"`
	Text  string `json:"text"`
}

// document is the part of document.json route 2 uses.
type document struct {
	Root       string                   `json:"root"`
	Nodes      map[string]node          `json:"nodes"`
	BlockOrder []string                 `json:"block_order"`
	NoteOrder  []string                 `json:"note_order"`
	Labels     map[string]documentLabel `json:"labels"`
	Citations  struct {
		Entries []citedEntry   `json:"entries"`
		Links   []citationLink `json:"links"`
	} `json:"citations"`
	Assets struct {
		Items map[string]mediaAsset `json:"items"`
	} `json:"assets"`
	Language struct {
		Tag    string `json:"tag"`
		Source string `json:"source"` // how the language is known (decision 111)
	} `json:"language"`
	// What the page names a header's formulas with (headerwords.go).
	MathMacros   any `json:"math_macros"`
	MathSpeech   any `json:"math_speech"`
	MathMeanings any `json:"math_meanings"`
	Frontmatter  struct {
		Title          any      `json:"title"`
		TitleBlocks    []string `json:"title_blocks"`
		TitleInferred  bool     `json:"title_inferred"`
		AbstractBlocks []string `json:"abstract_blocks"`
		Authors        []struct {
			Name string `json:"name"`
		} `json:"authors"`
		Decorations any `json:"decorations"`
	} `json:"frontmatter"`
	PageDecorations any `json:"page_decorations"` // of a document without typed front matter
	// The name of a document that types no title (paperdoc.TitleFallbackKey).
	Metadata struct {
		TitleFallback struct {
			Text string `json:"text"`
		} `json:"title_fallback"`
		// The lines set by hand as headings (paperdoc.InferredHeadingsKey).
		InferredHeadings []struct {
			Block string `json:"block"`
			Level int    `json:"level"`
		} `json:"inferred_headings"`
	} `json:"metadata"`
	abstractWord string // the paragraph that prints the word over the abstract (abstractword.go), "" for none
}

// layoutGlyph is a glyph of a layout page; Paint is nil for a space the layout added.
type layoutGlyph struct {
	ID             string  `json:"id"`
	Text           string  `json:"text"`
	Size           float64 `json:"size"`
	OutlineBinding struct {
		Paint *struct {
			Index    int        `json:"index"`
			Baseline [2]float64 `json:"baseline"`
			Advance  [2]float64 `json:"advance"`
			Font     string     `json:"font"`  // the PDF font, with its subset tag
			Glyph    string     `json:"glyph"` // the font's name for the glyph
		} `json:"paint"`
	} `json:"outline_binding"`
}

// layoutPage is a page of the layout.
type layoutPage struct {
	Number int           `json:"number"`
	Width  float64       `json:"width"`
	Height float64       `json:"height"`
	Glyphs []layoutGlyph `json:"glyphs"`
}

// paintedGlyph is a glyph the page paints, by its paint index.
type paintedGlyph struct {
	text     string
	baseline [2]float64
	font     string  // the PDF font, without its subset tag
	glyph    string  // the font's name for the glyph
	unknown  bool    // a paint index the layout skipped (a glyph it did not record): its position unknown
	advance  float64 // its horizontal advance in bp; 0 when the layout gives none
	size     float64 // its font's size in bp; 0 when the layout gives none
	fall     float64 // its vertical advance, downwards: of turned text
	spaced   bool    // the layout has a space after it
}

func readGzipJSON(path string, into any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	reader, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := json.NewDecoder(reader).Decode(into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// readDocument reads the document from an output directory's document.json.gz.
func readDocument(output string) (*document, error) {
	var bundle struct {
		Payload struct {
			Document document `json:"document"`
		} `json:"payload"`
	}
	if err := readGzipJSON(filepath.Join(output, "document.json.gz"), &bundle); err != nil {
		return nil, err
	}
	doc := bundle.Payload.Document
	if doc.Root == "" || len(doc.Nodes) == 0 {
		return nil, fmt.Errorf("%s: no document tree", output)
	}
	doc.markAbstractWord()
	return &doc, nil
}

// readLayout reads the painted glyphs of every page, by page number, from the layout parts.
func readLayout(output string) (map[int][]paintedGlyph, map[int]layoutPage, error) {
	parts, _ := filepath.Glob(filepath.Join(output, "layout", "pages-*.json.gz"))
	if len(parts) == 0 {
		return nil, nil, fmt.Errorf("%s: no layout parts (convert without --no-layout)", output)
	}
	slices.Sort(parts)
	glyphs, pages := map[int][]paintedGlyph{}, map[int]layoutPage{}
	for _, part := range parts {
		var content struct {
			Pages []layoutPage `json:"pages"`
		}
		if err := readGzipJSON(part, &content); err != nil {
			return nil, nil, err
		}
		for _, p := range content.Pages {
			painted := paintOrder(p)
			glyphs[p.Number] = painted
			p.Glyphs = nil
			pages[p.Number] = p
		}
	}
	return glyphs, pages, nil
}

// paintOrder lists a page's painted glyphs by paint index.
func paintOrder(p layoutPage) []paintedGlyph {
	var painted []paintedGlyph
	last := -1
	for _, glyph := range p.Glyphs {
		paint := glyph.OutlineBinding.Paint
		if paint == nil {
			if last >= 0 && glyph.Text != "" && strings.TrimSpace(glyph.Text) == "" {
				painted[last].spaced = true
			}
			continue
		}
		for len(painted) <= paint.Index {
			painted = append(painted, paintedGlyph{unknown: true})
		}
		painted[paint.Index] = paintedGlyph{text: glyph.Text, size: glyph.Size, baseline: paint.Baseline, advance: paint.Advance[0], fall: paint.Advance[1],
			font: paint.Font[strings.IndexByte(paint.Font, '+')+1:], glyph: paint.Glyph}
		last = paint.Index
	}
	return painted
}

// upright turns a glyph set at a right angle, and a rectangle with it, so that the glyph reads from left to right: a link in
// a table's turned head lies along the glyphs' own direction. Any other glyph stays as it is.
func (g paintedGlyph) upright(rect bounds) (paintedGlyph, bounds) {
	turn, length := quarterTurn(g.advance, g.fall)
	if turn == nil {
		return g, rect
	}
	g.baseline, g.advance, g.fall = turn(g.baseline), length, 0
	a, b := turn([2]float64{rect[0], rect[1]}), turn([2]float64{rect[2], rect[3]})
	return g, bounds{min(a[0], b[0]), min(a[1], b[1]), max(a[0], b[0]), max(a[1], b[1])}
}

// quarterTurn is the turn that makes an advance point to the right, and its length; nil for one that does, or that points
// along no edge of the page.
func quarterTurn(across, down float64) (turn func([2]float64) [2]float64, length float64) {
	const slant = 0.01
	switch {
	case math.Abs(across) <= slant*math.Abs(down) && down < 0:
		return func(at [2]float64) [2]float64 { return [2]float64{-at[1], at[0]} }, -down
	case math.Abs(across) <= slant*math.Abs(down) && down > 0:
		return func(at [2]float64) [2]float64 { return [2]float64{at[1], -at[0]} }, down
	case math.Abs(down) <= slant*math.Abs(across) && across < 0:
		return func(at [2]float64) [2]float64 { return [2]float64{-at[0], -at[1]} }, -across
	}
	return nil, 0
}

// inBox reports whether a glyph is a link's whose box is given, along its own direction.
func (g paintedGlyph) inBox(rect bounds) bool {
	g, rect = g.upright(rect)
	return insideRect(g.snapped(rect), rect)
}

// onLine reports whether it is so on the line the box marks.
func (g paintedGlyph) onLine(rect bounds) bool {
	g, rect = g.upright(rect)
	return onLinkLine(g.snapped(rect), rect)
}

// linkMargin is how far (bp) a link's box may reach into a glyph that is not the link's: hyperref draws the box 1 pt wider
// than the link's text (\pdflinkmargin). In nine documents with 1500 such neighbours none lies deeper in a box than
// 1.0 bp, and no glyph of a link that sticks out of its box less than 2.2 bp.
const linkMargin = 1.3

// snapped is the glyph's origin, moved across the box's left or right edge when the glyph straddles it, to the side it
// belongs to. A link's own glyph sticks out of the box where microtype sets it into the margin of the page, the "("
// at a line's beginning, the full stop at its end; the glyphs before and after a link reach into the box by its margin.
func (g paintedGlyph) snapped(rect bounds) [2]float64 {
	x := g.baseline[0]
	end := x + float64(g.advance) // rounded before the sum: no fused multiply-add on arm64 (decision 132)
	switch {
	case x < rect[0] && end-rect[0] > linkMargin:
		x = rect[0]
	case x <= rect[2] && end > rect[2] && rect[2]-x <= linkMargin:
		x = end
	}
	return [2]float64{x, g.baseline[1]}
}
