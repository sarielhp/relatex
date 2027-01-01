package papersource

import (
	"math"
	"strconv"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// printedLetter is a glyph of the text of a block, outside its formulas: the letters it stands for, its slot in TeX's record, its line in bp
// down the page and its size.
type printedLetter struct {
	page       int
	slot       reading.SlotKey
	count      int
	base, size float64
}

// textLetters are the glyphs of the text of the wanted blocks, in the order TeX recorded them.
func (s *Source) textLetters(document *paperdoc.Document, wanted func(id string) bool) (map[string][]printedLetter, error) {
	index := s.documentOwners(document)
	letters := map[string][]printedLetter{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		g := page.Glyphs
		if !wholeGlyphs(page) || len(g.Formula) != len(g.Text) {
			return true, nil
		}
		y := int64(0)
		for at := range g.Text {
			y += g.DY[at]
			if g.Formula[at] != 0 {
				continue
			}
			if id := index.owner(page.Page, 0, g.Owner[at], g.Slot[at], g.Text[at]); wanted(id) {
				letters[id] = append(letters[id], printedLetter{page: page.Page, slot: reading.SlotKey{Owner: g.Owner[at], Slot: g.Slot[at]},
					count: printedLetters(g.Text[at]), base: bigPoints(y), size: bigPoints(page.Fonts[strconv.FormatInt(g.Font[at], 10)].Size)})
			}
		}
		return true, nil
	})
	return letters, err
}

// documentOwners tells the block of each glyph.
func (s *Source) documentOwners(document *paperdoc.Document) *ownerIndex {
	index := newOwnerIndex(document, s.retention, s.slotBlocks, s.leads)
	index.flowBlocks, index.decorations = s.flowBlocks, s.ownerHints.decorations
	index.qedAliases, index.noteCalls = s.ownerHints.qedAliases, s.ownerHints.noteCalls
	return index
}

// printedLetters counts the letters of a text, a ligature as the letters it joins, a letter with its accent as one.
func printedLetters(text string) int {
	count := 0
	for _, letter := range norm.NFKC.String(text) {
		if !unicode.IsSpace(letter) {
			count++
		}
	}
	return count
}

// lettersOfSpan counts the letters of a span outside formulas.
func lettersOfSpan(span *paperdoc.Span) int {
	if span == nil || span.Type == "math" || span.Text == nil {
		return 0
	}
	return printedLetters(*span.Text)
}

// letterEnds are the numbers of letters up to the end of each span and of each glyph; false when the two count differently, and no place of one
// is known in the other.
func letterEnds(content []*paperdoc.Span, letters []printedLetter) (spans, glyphs []int, ok bool) {
	ofSpans, ofGlyphs := 0, 0
	for _, span := range content {
		ofSpans += lettersOfSpan(span)
		spans = append(spans, ofSpans)
	}
	for _, letter := range letters {
		ofGlyphs += letter.count
		glyphs = append(glyphs, ofGlyphs)
	}
	return spans, glyphs, ofSpans == ofGlyphs && ofSpans > 0
}

// lowerScripts takes the mark of a superscript off words that TeX printed on the line of the words beside them, in their size: the record calls
// the words of a citation raised when a box around the whole paragraph is (a tcolorbox, papers5/1187).
func (s *Source) lowerScripts(document *paperdoc.Document) error {
	raised := map[string]bool{}
	for id, node := range document.Nodes {
		if node == nil || node.Type != "paragraph" {
			continue
		}
		for _, span := range node.Content {
			raised[id] = raised[id] || superscript(span)
		}
	}
	letters, err := s.textLetters(document, func(id string) bool { return raised[id] })
	for id, printed := range letters {
		lowerWords(document.Nodes[id].Content, printed)
	}
	return err
}

func superscript(span *paperdoc.Span) bool {
	return span != nil && span.Type != "math" && span.Script != nil && *span.Script == "super"
}

func noteMark(span *paperdoc.Span) bool {
	return span != nil && span.Type == "note_reference"
}

func lowerWords(content []*paperdoc.Span, letters []printedLetter) {
	spans, glyphs, ok := letterEnds(content, letters)
	if !ok {
		return
	}
	for from := 0; from < len(content); from++ {
		if !superscript(content[from]) {
			continue
		}
		end := from + 1
		for end < len(content) && superscript(content[end]) {
			end++
		}
		start := 0
		if from > 0 {
			start = spans[from-1]
		}
		// The mark of a note is raised itself, though not recorded as a superscript (papers3/0632: "Mishra∗1").
		behindNote, beforeNote := from > 0 && noteMark(content[from-1]), end < len(content) && noteMark(content[end])
		if onLine(letters, glyphs, start, spans[end-1], !behindNote, !beforeNote) {
			for _, span := range content[from:end] {
				span.Script = nil
			}
		}
		from = end - 1
	}
}

// onLine is whether the letters after the first start ones, up to end, stand on the line of the letter before or behind them, in its size, where
// that letter counts.
func onLine(letters []printedLetter, ends []int, start, end int, before, behind bool) bool {
	var words []printedLetter
	var beside []printedLetter
	for at, letter := range letters {
		switch {
		case ends[at] > start && ends[at] <= end:
			words = append(words, letter)
		case before && ends[at] == start || behind && ends[at] > end && len(beside) < 2 && ends[at]-letter.count == end:
			beside = append(beside, letter)
		}
	}
	for _, word := range beside {
		same := len(words) > 0
		for _, letter := range words {
			same = same && letter.page == word.page && math.Abs(letter.base-word.base) <= 0.1 && math.Abs(letter.size-word.size) <= 0.1
		}
		if same {
			return true
		}
	}
	return false
}
