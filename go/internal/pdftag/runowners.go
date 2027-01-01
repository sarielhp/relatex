package pdftag

import (
	"slices"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The text runs of a block cut at its tables (a11y-106). The owners name the block, not its runs:
// TeX shipped the panel labels of papers5 1333 ("(a) Ovarian", then a table, "(b) Pancreatic", …)
// and the caption, table and note of a deluxetable (papers2 0352) as one paragraph's flow items. Its
// table cells are placed by the tables' geometry (cells.go); the rest of its glyphs were left to the
// text alignment, which looked for each label anywhere and took the "(" of the next one or lost a
// label to another paragraph that spelled it. TeX ships a block's content in order, so its glyphs
// that no cell took spell its text runs one after the other: they are shared out in TeX's order, each
// glyph to the run whose text it continues.

// runSkip is how many characters of a run a glyph may skip to continue it (a character the layout
// did not paint, such as an accent TeX built from two glyphs).
const runSkip = 4

// runCursor is where the sharing out of one block stands: its run and the characters taken of it.
type runCursor struct {
	runs  []string
	texts [][]rune
	caps  [][]bool // per character of texts: set in small capitals, matching either case (nil: none)
	run   int
	at    int
	// titleHandOn is a bare run-in block's (bareTitleBlock): only then does a title run read to
	// its end hand on to the body's first glyph, at offset 0 of the body. An ordinary block cut
	// at its tables has no hand-on beyond the first later run that begins with the glyph.
	titleHandOn bool
}

// runTexts are the text runs' characters, as the text check normalizes them.
func (t *tagger) runTexts(runs []string) [][]rune {
	texts := make([][]rune, len(runs))
	for index, leaf := range runs {
		texts[index] = []rune(t.leafText[leaf].text)
	}
	return texts
}

// runCaps are the runs' small-capitals marks, beside runTexts.
func (t *tagger) runCaps(runs []string) [][]bool {
	caps := make([][]bool, len(runs))
	for index, leaf := range runs {
		caps[index] = t.leafText[leaf].caps
	}
	return caps
}

// spells reports whether the glyph's characters are the run's from at on: the font of a small capital names
// the capital (papers6 0369 "ENEMIES" for enemies, papers5 1246 "DDPAE"), so those match in either case.
func (c *runCursor) spells(run, at int, glyph []rune) bool {
	text := c.texts[run]
	if at+len(glyph) > len(text) {
		return false
	}
	var caps []bool
	if run < len(c.caps) {
		caps = c.caps[run]
	}
	for i, r := range glyph {
		want := text[at+i]
		if r != want && (at+i >= len(caps) || !caps[at+i] || unicode.ToLower(r) != unicode.ToLower(want)) {
			return false
		}
	}
	return true
}

// shareRuns gives the open glyphs of a page that the owners give a cut block (blocks) the block's text
// run they continue, in TeX's order (pairs: paint index to TeX glyph); cursors carry each block from
// page to page. A glyph that continues no run is left open.
func (t *tagger) shareRuns(cursors map[string]*runCursor, painted []paintedGlyph, pairs map[int]int,
	blocks, leaves []string, decided []bool) {
	var order []int
	for index, block := range blocks {
		if block != "" && !decided[index] && len(t.builder.textRuns[block]) > 0 {
			order = append(order, index)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return pairs[a] - pairs[b] })
	for at := 0; at < len(order); at++ {
		index := order[at]
		block := blocks[index]
		cursor := cursors[block]
		if cursor == nil {
			runs := t.builder.textRuns[block]
			cursor = &runCursor{runs: runs, texts: t.runTexts(runs), caps: t.runCaps(runs),
				titleHandOn: t.builder.bareTitleBlock(block) != ""}
			cursors[block] = cursor
		}
		if at+1 < len(order) && order[at+1] == index+1 {
			if leaf := cursor.takeAccented(painted, index); leaf != "" {
				leaves[index], decided[index] = leaf, true
				leaves[index+1], decided[index+1] = leaf, true
				at++
				continue
			}
		}
		if leaf := cursor.take([]rune(withoutHyphens(string(normalized(painted[index].text))))); leaf != "" {
			leaves[index], decided[index] = leaf, true
		}
	}
}

// takeAccented takes the accent at index and the letter TeX painted over it as the one letter the model
// holds ("´" and "n" as "ń": Kryściński under times); "" when they are no such pair or no run goes on with it.
func (c *runCursor) takeAccented(painted []paintedGlyph, index int) string {
	mark := accentOver(painted, index)
	if mark == 0 {
		return ""
	}
	letter := []rune(norm.NFC.String(accentBase(string(normalized(painted[index+1].text))) + string(mark)))
	if len(letter) != 1 {
		return ""
	}
	return c.take(letter)
}

// take moves the cursor past a glyph's characters and returns the run they continue, "" for none
// (a hyphen, which the text check drops, continues the current run):
// the current run where it goes on with them (within runSkip characters), else the first later run
// that begins with them. The one hand-on past a run read to its end is a bare run-in block's
// title handing on to its body at offset 0 only (papers6 0584); it never skips characters of
// the next run, so a stray glyph after a table-cut run stays open instead of binding into the
// next run past its first character (a stray "b" before "(b) Pancreatic").
func (c *runCursor) take(glyph []rune) string {
	if len(glyph) == 0 {
		return c.runs[c.run]
	}
	texts := c.texts
	current := texts[c.run]
	for skip := 0; skip <= runSkip && c.at+skip+len(glyph) <= len(current); skip++ {
		if c.spells(c.run, c.at+skip, glyph) {
			c.at += skip + len(glyph)
			return c.runs[c.run]
		}
	}
	if c.titleHandOn && c.run == 0 && c.at >= len(current) && c.run+1 < len(texts) {
		if c.spells(c.run+1, 0, glyph) {
			c.run, c.at = c.run+1, len(glyph)
			return c.runs[c.run]
		}
	}
	for next := c.run + 1; next < len(texts); next++ {
		if c.spells(next, 0, glyph) {
			c.run, c.at = next, len(glyph)
			return c.runs[c.run]
		}
	}
	return ""
}
