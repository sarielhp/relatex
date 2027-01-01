package papersource

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The entries of a printed contents list end in a page number at the right edge, behind a fill or a line of dots. The class sets them with
// skips of its own (\parfillskip -\rightskip), so the rules for \hfill in a paragraph do not know the line: here the number and the gap tell.

var (
	contentsTitles = map[string]bool{"contents": true, "table of contents": true, "list of figures": true, "list of tables": true}
	contentsPage   = regexp.MustCompile(`^(?:\d{1,4}|[ivxlcdm]{1,7})$`)
	contentsTail   = regexp.MustCompile(`\s(?:\d{1,4}|[ivxlcdm]{1,7})$`)
)

const (
	longestEntry = 200
	// narrowGapEm is more than a space between two words, in em.
	narrowGapEm = 0.6
	// sameEdge is the rounding of the right ends of two lines, in bp.
	sameEdge = 0.5
)

// contentsEntries are the paragraphs behind the title of a contents list that end in a page number.
func contentsEntries(doc *paperdoc.Document) map[string]bool {
	entries, titled := map[string]bool{}, false
	for _, id := range doc.MainBlockOrder {
		node := doc.Nodes[id]
		if node == nil {
			continue
		}
		text := strings.TrimSpace(spansText(node.Content))
		if titled && node.Type == "paragraph" && len(text) < longestEntry && contentsTail.MatchString(text) {
			entries[id] = true
			continue
		}
		titled = contentsTitles[strings.ToLower(strings.TrimRightFunc(text, unicode.IsPunct))]
	}
	return entries
}

// pageNumbersToEdge puts the gap before the page numbers of the entries, in the last line of each. A gap wide by itself tells the number;
// a title that nearly reaches the number leaves a narrow one, which tells it when the line ends where the lines with a wide gap end.
func pageNumbersToEdge(doc *paperdoc.Document, entries map[string]bool, lines map[string][]flushLine) {
	var edges []float64
	narrow := map[string][]flushGlyph{}
	for id := range entries {
		if len(lines[id]) == 0 {
			continue
		}
		line := lines[id][len(lines[id])-1]
		number, gap := entryNumber(beforeNumber(lines[id]))
		switch {
		case gap >= flushMinGapEm:
			edges = append(edges, line.right)
			gapBeforeNumber(doc, id, number)
		case gap >= narrowGapEm:
			narrow[id] = number
		}
	}
	for id, number := range narrow {
		right := number[len(number)-1].right
		if slices.ContainsFunc(edges, func(edge float64) bool { return math.Abs(edge-right) <= sameEdge }) {
			gapBeforeNumber(doc, id, number)
		}
	}
}

// beforeNumber are the glyphs of the last line of an entry. The glyph map ends a line behind a fraction or a root: a number that stands
// alone in the last one is joined to what is left of it at its height.
func beforeNumber(lines []flushLine) []flushGlyph {
	last := lines[len(lines)-1]
	glyphs := slices.Clone(last.glyphs)
	for _, line := range slices.Backward(lines[:len(lines)-1]) {
		if !contentsPage.MatchString(compactNorm(glyphText(glyphs))) || line.right > last.left {
			break
		}
		if line.bottom <= last.top || line.top >= last.bottom {
			continue // the denominator
		}
		glyphs = append(slices.Clone(line.glyphs), glyphs...)
	}
	return glyphs
}

func gapBeforeNumber(doc *paperdoc.Document, id string, number []flushGlyph) {
	node := doc.Nodes[id]
	if content, ok := insertGapBeforeRight(node.Content, rightTokens(number), doc); ok {
		node.Content = content
	}
}

// entryNumber is the page number at the end of a line and the gap between the title and it, in ems; no gap without a number.
func entryNumber(line []flushGlyph) ([]flushGlyph, float64) {
	at := len(line)
	for at > 0 && line[at-1].formula == 0 && (at == len(line) || line[at].left-line[at-1].right < flushMinGapEm*line[at].em/4) &&
		contentsPage.MatchString(compactNorm(glyphText(line[at-1:]))) {
		at--
	}
	if at == 0 || at == len(line) {
		return nil, 0
	}
	last := at - 1
	for last > 0 && strings.Trim(line[last].text, ".·…") == "" {
		last--
	}
	return line[at:], (line[at].left - line[last].right) / line[at].em
}

func glyphText(glyphs []flushGlyph) string {
	var text strings.Builder
	for _, glyph := range glyphs {
		text.WriteString(glyph.text)
	}
	return text.String()
}
