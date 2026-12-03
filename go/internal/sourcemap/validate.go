package sourcemap

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/mathsource"
	"github.com/sarielhp/relatex/internal/mathtokens"
	"github.com/sarielhp/relatex/internal/sourcetext"
	"github.com/sarielhp/relatex/internal/stagefail"
)

type mapError string

func (e mapError) Error() string { return string(e) }

// Schema is GlyphSourceMap::SCHEMA.
const Schema = "source-map-2.0"

// Precisions is GlyphSourceMap::PRECISIONS.
var Precisions = []string{"exact", "macro", "math", "line", "none"}

var hexDigest = regexp.MustCompile(`\A[0-9a-f]{64}\z`)

// ValidateDigestString validates a 64-character lowercase hexadecimal SHA-256 digest.
func ValidateDigestString(text string) error {
	if !hexDigest.MatchString(text) {
		return mapError("Invalid evidence digest")
	}
	return nil
}

// SourceCatalogEntry is one entry in a source map's sources catalog.
type SourceCatalogEntry struct {
	SHA256  string
	HasText bool
	Text    string
}

// ValidateCatalogTyped checks a typed source catalog against the source files' digests.
func ValidateCatalogTyped(sources map[string]SourceCatalogEntry, files map[string]string, textDiffers string) error {
	keys := make([]string, 0, len(sources))
	for key := range sources {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, name := range keys {
		record := sources[name]
		fileDigest, ok := files[name]
		if !ok || record.SHA256 != fileDigest {
			return mapError("Source catalog identity differs")
		}
		if !record.HasText {
			continue
		}
		sum := sha256.Sum256([]byte(record.Text))
		if hex.EncodeToString(sum[:]) != record.SHA256 {
			return mapError(textDiffers)
		}
	}
	return nil
}

// sourceText is a source file read for placements: its text, its formula spans, its visible
// characters.
type sourceText struct {
	text    string
	spans   map[[2]int]bool
	visible *sourcetext.Visible
	bodies  [][2]int
	runs    []rune
	tokens  map[[2]int][]mathtokens.Token
}

func newSourceText(text string) *sourceText {
	spans := mathsource.NewSourceText(text, nil).Spans
	entry := &sourceText{text: text, spans: map[[2]int]bool{}, runs: []rune(text), tokens: map[[2]int][]mathtokens.Token{}}
	masks := []sourcetext.Span{}
	for _, span := range spans {
		entry.spans[[2]int{span.Start, span.Stop}] = true
		rows := mathsource.RowSpans(text, span)
		for _, row := range rows {
			entry.spans[row] = true
		}
		entry.bodies = append(entry.bodies, rows...)
		if first, last, ok := mathsource.BodyRange(text, span); ok {
			entry.bodies = append(entry.bodies, [2]int{first, last})
		}
		masks = append(masks, sourcetext.Span{Start: span.Start, Stop: span.Stop})
	}
	entry.visible = sourcetext.New(text, masks)
	return entry
}

// UnsafeName is a source path that escapes the snapshot.
func UnsafeName(name string) bool {
	if strings.HasPrefix(name, "/") {
		return true
	}
	parts := strings.Split(name, "/")
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return true
		}
	}
	return false
}

func (s *sourceText) honestText(wordText string, continues bool, precision string, start, stop int) bool {
	switch precision {
	case "exact":
		return exactText(wordText, continues, s.visible, start, stop)
	case "macro":
		return s.visible.At(start) == `\`
	case "math":
		return s.spans[[2]int{start, stop}] || s.spellsTokensText(wordText, start, stop)
	}
	return false
}

func (s *sourceText) spellsTokensText(wordText string, start, stop int) bool {
	best := [2]int{-1, -1}
	for _, body := range s.bodies {
		if body[0] <= start && stop <= body[1] && (best[0] < 0 || body[1]-body[0] < best[1]-best[0]) {
			best = body
		}
	}
	if best[0] < 0 {
		return false
	}
	tokens, cached := s.tokens[best]
	if !cached {
		tokens = mathtokens.Tokenize(s.runs, best[0], best[1])
		s.tokens[best] = tokens
	}
	return mathtokens.Spells(tokens, start, stop, wordText)
}

func exactText(typeset string, continues bool, visible *sourcetext.Visible, start, stop int) bool {
	units := visible.UnitsWithin(start, stop)
	if len(units) == 0 || units[0].Start != start || units[len(units)-1].Stop != stop {
		return false
	}
	var source strings.Builder
	for _, unit := range units {
		source.WriteString(unit.Char)
	}
	if continues {
		typeset = fold.TrimLineBreakHyphen(typeset)
	}
	return dropBlanks(sourcetext.Fold(source.String())) == dropBlanks(sourcetext.Fold(typeset))
}

func dropBlanks(text string) string { return strings.NewReplacer(" ", "", "\t", "").Replace(text) }

type sourceSpan struct {
	start, stop int
	bytes       [2]int
}

func (s *sourceText) placement(line, end, first, last int) (sourceSpan, error) {
	lineStart, ok := s.visible.LineStart(line)
	endStart, endOK := s.visible.LineStart(end)
	if !ok || !endOK {
		return sourceSpan{}, stagefail.Failure{Message: "index outside of array bounds", Lookup: true}
	}
	start, stop := lineStart+first, endStart+last
	if start < 0 || stop <= start || stop > s.visible.Length() {
		return sourceSpan{}, refusal("Invalid source span")
	}
	// The byte slices start at their respective lines, even for spans whose
	// absolute endpoints would otherwise be valid with a negative column.
	if start < lineStart {
		return sourceSpan{}, fmt.Errorf("runtime error: slice bounds out of range [%d:%d]", lineStart, start)
	}
	if stop < endStart {
		return sourceSpan{}, fmt.Errorf("runtime error: slice bounds out of range [%d:%d]", endStart, stop)
	}
	firstByte, lastByte, _ := s.visible.ByteOffsets(line, end, first, last)
	return sourceSpan{start: start, stop: stop, bytes: [2]int{firstByte, lastByte}}, nil
}
