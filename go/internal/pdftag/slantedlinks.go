package pdftag

import (
	"math"
	"slices"
	"strings"
)

// The links of slanted text (a table's heads at 60 degrees). A link's box has its sides along the page's, so it reaches past
// the ends of slanted words and holds the bracket before a citation's number. The document says which words are the link's.

// linkBrackets stand around a reference and are not its link's.
const linkBrackets = "()[]{},;"

// withoutBrackets is a link's run of glyphs, a slanted one without the brackets that are not the link's.
func (t *tagger) withoutBrackets(number int, leaf string, run []int) []int {
	painted := t.painted[number]
	if len(run) == 0 || !painted[run[0]].slanted() {
		return run
	}
	return bareRun(painted, run, t.builder.linkedWords(leaf))
}

// bareRun is a run of glyphs without the brackets and commas at its ends, where one of the links' texts (words) is spelled
// so and none as the whole run; any other run stays.
func bareRun(painted []paintedGlyph, run []int, words []string) []int {
	bracket := func(ordinal int) bool {
		text := string(normalized(painted[ordinal].text))
		return text != "" && strings.Trim(text, linkBrackets) == ""
	}
	first, last := 0, len(run)
	for first < last && bracket(run[first]) {
		first++
	}
	for last > first && bracket(run[last-1]) {
		last--
	}
	spelled := func(ordinals []int) string {
		var text strings.Builder
		for _, ordinal := range ordinals {
			text.WriteString(string(normalized(painted[ordinal].text)))
		}
		return withoutHyphens(text.String())
	}
	if first == last || slices.Contains(words, spelled(run)) || !slices.Contains(words, spelled(run[first:last])) {
		return run
	}
	return run[first:last]
}

// slanted reports whether a glyph advances along no edge of the page.
func (g paintedGlyph) slanted() bool {
	turn, _ := quarterTurn(g.advance, g.fall)
	return turn == nil && math.Abs(g.fall) > .01*math.Abs(g.advance)
}

// linkedWords are the texts of a leaf that the document has as links, without spaces and hyphens.
func (b *builder) linkedWords(leaf string) []string {
	var words []string
	for _, p := range b.pieces() {
		if p.leaf == leaf && p.kind == pieceText && (p.cites != 0 || p.label != "") {
			words = append(words, withoutHyphens(string(normalized(p.text))))
		}
	}
	return words
}
