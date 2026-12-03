package layout

import (
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/nativetrace"
)

// Glyph is one structured-text character bound to its ink quad, optional ActualText,
// Unicode paint binding, and (after svgoutline.Bind) SVG outline.
type Glyph struct {
	ID                string
	Line              int64
	Text              string
	MetricQuad        [8]float64
	InkQuad           [8]float64
	HasInkQuad        bool
	Baseline          [2]float64
	Font              string
	HasFont           bool
	Size              float64
	Color             string
	HasColor          bool
	ActualText        string
	HasActualText     bool
	UnicodeBinding    *PaintGlyph
	UnicodeComponents []*Glyph
	boundMap          map[string]any
}

// CharGlyphMap maps a character range within a word's normalized text to its glyph ID.
type CharGlyphMap struct {
	Glyph      string
	Characters [2]int64
}

// Word is a run of non-whitespace glyphs on one line.
type Word struct {
	ID                 string
	Page               int64
	Line               int64
	Text               string
	NormalizedText     string
	Boxes              [][4]float64
	BoxKind            string
	Baseline           [2]float64
	CharactersToGlyphs []CharGlyphMap
}

// glyphsFor is PDFLayout#glyphs_for: a page's structured-text characters, line by line.
func glyphsFor(page *nativetrace.Node, number int64) []*Glyph {
	records := []*Glyph{}
	for lineIndex, line := range page.Descendants("line") {
		for _, char := range line.Descendants("char") {
			font := char.Parent
			quad := nativetrace.Floats(attribute(char, "quad"))
			if len(quad) != 8 || !finite(quad) {
				fail("Invalid PDF glyph quad")
			}
			text := attribute(char, "c")
			x, y := nativetrace.Float(attribute(char, "x")), nativetrace.Float(attribute(char, "y"))
			name, named := structuredFontName(font)
			size, sized := font.Attr("size")
			if !sized {
				fail("can't convert nil into Float")
			}
			color, colored := char.Attr("color")
			var metricQuad [8]float64
			copy(metricQuad[:], quad)
			records = append(records, &Glyph{
				ID:         fmt.Sprintf("p%d-g%d", number, len(records)+1),
				Line:       int64(lineIndex + 1),
				Text:       text,
				MetricQuad: metricQuad,
				Baseline:   [2]float64{x, y},
				Font:       name,
				HasFont:    named,
				Size:       nativetrace.Float(size),
				Color:      color,
				HasColor:   colored,
			})
		}
	}
	return records
}

// structuredFontName is a structured-text font's name. MuPDF writes a name holding bytes outside printable
// ASCII as hexname, its bytes in hexadecimal (a subset font named "MUFUZY弫ArialMT", papers2/0385);
// the paint trace writes the same bytes as the font attribute, so the decoded name binds the two.
func structuredFontName(font *nativetrace.Node) (string, bool) {
	if name, named := font.Attr("name"); named {
		return name, true
	}
	encoded, ok := font.Attr("hexname")
	if !ok {
		return "", false
	}
	decoded, err := hex.DecodeString(encoded)
	if err != nil {
		fail("Invalid structured-text font hexname")
	}
	return string(decoded), true
}

func finite(values []float64) bool {
	for _, value := range values {
		if math.IsInf(value, 0) || math.IsNaN(value) {
			return false
		}
	}
	return true
}

// hasSpace is text.match?(/\s/): an ASCII whitespace character anywhere.
func hasSpace(text string) bool { return strings.ContainsAny(text, " \t\n\v\f\r") }

// wordsFor is PDFLayout#words_for: runs of glyphs on one line between whitespace.
func wordsFor(glyphs []*Glyph, page int64) []Word {
	words := []Word{}
	current := []*Glyph{}
	for _, glyph := range glyphs {
		if hasSpace(glyph.Text) || (len(current) > 0 && current[len(current)-1].Line != glyph.Line) {
			if len(current) > 0 {
				words = append(words, wordData(current, page, len(words)+1))
			}
			current = []*Glyph{}
		}
		if !hasSpace(glyph.Text) {
			current = append(current, glyph)
		}
	}
	if len(current) > 0 {
		words = append(words, wordData(current, page, len(words)+1))
	}
	return words
}

func wordData(glyphs []*Glyph, page int64, index int) Word {
	offset := int64(0)
	mapping := make([]CharGlyphMap, len(glyphs))
	var text strings.Builder
	xs, ys := make([]float64, 0, len(glyphs)*4), make([]float64, 0, len(glyphs)*4)
	for position, glyph := range glyphs {
		length := int64(utf8.RuneCountInString(norm.NFKC.String(glyph.Text)))
		mapping[position] = CharGlyphMap{Glyph: glyph.ID, Characters: [2]int64{offset, offset + length}}
		offset += length
		text.WriteString(glyph.Text)
		for corner := 0; corner < 8; corner += 2 {
			xs = append(xs, glyph.InkQuad[corner])
			ys = append(ys, glyph.InkQuad[corner+1])
		}
	}
	joined := text.String()
	first := glyphs[0]
	return Word{
		ID:                 fmt.Sprintf("p%d-w%d", page, index),
		Page:               page,
		Line:               first.Line,
		Text:               joined,
		NormalizedText:     norm.NFKC.String(joined),
		Boxes:              [][4]float64{{geometry.Minimum(xs), geometry.Minimum(ys), geometry.Maximum(xs), geometry.Maximum(ys)}},
		BoxKind:            "ink",
		Baseline:           first.Baseline,
		CharactersToGlyphs: mapping,
	}
}
