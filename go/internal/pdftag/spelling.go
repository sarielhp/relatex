package pdftag

import (
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/confusables"
	"github.com/sarielhp/relatex/internal/glyphnames"
	"golang.org/x/text/unicode/norm"
)

// Which glyphs get the document's character (decision 148). A text leaf whose glyphs, read in
// order, spell the model's text except for symbols the font names otherwise (cmsy's bardbl, which
// the kernel's table reads ∥ where the document writes ‖, papers3 0629; a typewriter font's en
// dash painted with its hyphen glyph, papers4 0995) gets the model's character for each of those
// glyphs. The leaf's glyphs are aligned with the model's text character by character: equal
// characters match (a small capital in either case, as the order check reads it; U+FFFD, which
// the check reads as any character of a font the tagging spelled), a hyphen may be left out (the
// check drops hyphens), and a glyph of one character that is no letter and no digit may stand for
// a model character that is no letter and no digit only when Unicode calls the two the same
// character: their UTS #39 skeletons (internal/confusables, Unicode's confusables.txt) are equal,
// as ‖ and ∥ (both "ll") and – and - are. A + glyph never stands for a −, nor < for ≤: such a leaf
// fails the order check as before. A glyph the PDF spells as some other character altogether (latexsym's \Box, which
// the PDF's ToUnicode reads "2": papers 0182) gets the model's symbol when the glyph table says the font's name for
// that glyph is that very symbol (lasy10 a50 is U+25A1); a bitmap font has no name, so its glyph gets the model's symbol when
// a font the table names by slot has that symbol in the glyph's slot (ifsym10's \Telephone, slot 40, reads "("). Only an alignment that uses every character of both sides is
// taken; letters and digits must agree as they are, so a word bound to the wrong leaf is never
// respelled.
//
// An accent that TeX paints by itself over the letter after it (accentOver) is read with it as one character: the letter gets
// the accented one of the document and the accent nothing, or a voice says "grave accent, a".

// maxSpellCells bounds the alignment's table (characters times hyphens).
const maxSpellCells = 5_000_000

// bitmapFont is the name the trace gives a Type 3 font, which names none: its resource's (F26).
var bitmapFont = regexp.MustCompile(`^(?:F\d+$|Type3)`)

// readRune is a character of a leaf's glyphs as the check reads them.
type readRune struct {
	r      rune
	ref    glyphRef
	single bool   // the glyph reads as this one character
	turned bool   // it is printed sideways
	named  string // the characters the glyph table gives the font's name for the glyph, "" when unknown
	slots  string // the characters the table's fonts named by slot have in a bitmap font's slot
}

// spellLeaves records the document's character of every glyph of a text leaf that the font
// spells otherwise.
func (t *tagger) spellLeaves() {
	byLeaf := t.textGlyphs()
	t.spelled = map[glyphRef]string{}
	names := t.options.glyphNames()
	for _, leaf := range slices.Sorted(maps.Keys(byLeaf)) {
		want, ok := t.leafText[leaf]
		if !ok || !textRoles[t.roleOf(leaf)] {
			continue
		}
		refs := byLeaf[leaf]
		maps.Copy(t.spelled, spellLeaf(t.painted, refs, want, names))
	}
	t.report.ActualText = len(t.spelled)
}

// linkHost is the text leaf a Link's leaf (linkLeaf) belongs to, a Link's in a Link too; any other leaf is its own.
func linkHost(leaf string) string {
	for {
		at := strings.LastIndex(leaf, "#a")
		if at < 0 || at+2 == len(leaf) || strings.Trim(leaf[at+2:], "0123456789") != "" {
			return leaf
		}
		leaf = leaf[:at]
	}
}

// spellLeaf aligns one leaf's glyphs with its model text; the glyphs to respell, with the model's
// character.
func spellLeaf(painted map[int][]paintedGlyph, refs []glyphRef, want expectedText, names glyphnames.Table) map[glyphRef]string {
	var read []readRune
	for _, ref := range refs {
		page := painted[ref.page]
		if ref.index >= len(page) {
			continue
		}
		glyph := page[ref.index]
		text := normalized(glyph.text)
		named, slots := "", ""
		if glyph.glyph != "" {
			named = names.SpellIn(glyph.font, glyph.glyph)
		}
		if bitmapFont.MatchString(glyph.font) {
			slots = names.SpellSlot(glyph.glyph)
		}
		for _, r := range text {
			read = append(read, readRune{r: r, ref: ref, single: len(text) == 1, turned: math.Abs(glyph.fall) > math.Abs(glyph.advance), named: named, slots: slots})
		}
	}
	model := []rune(want.text)
	if string(readPlain(read)) == want.text {
		return nil
	}
	read, accents := composeAccents(painted, read, strings.ToLower(want.text))
	others := align(read, model, want.caps)
	if len(accents) == 0 {
		return others
	}
	maps.Copy(accents, others)
	return accents
}

// composeAccents reads each accent painted over the letter after it, or the one before it (a cedilla), with that letter, as
// the composed character, where the model's text, in lower case, has it between the same characters; also what the two are
// then written as, the accent as nothing.
func composeAccents(painted map[int][]paintedGlyph, read []readRune, model string) ([]readRune, map[glyphRef]string) {
	accents := map[glyphRef]string{}
	var composed []readRune
	for at := 0; at < len(read); at++ {
		accent, letter, text := accentPair(painted, read, at)
		if both := underAccented(painted, read, at, text); both != "" && besideInModel(composed, both, read[at+3:], model) {
			accents[accent.ref], accents[letter.ref], accents[read[at+2].ref] = "", both, ""
			for _, r := range both {
				composed = append(composed, readRune{r: r, ref: letter.ref})
			}
			at += 2
			continue
		}
		if text == "" || !besideInModel(composed, text, read[at+2:], model) {
			composed = append(composed, read[at])
			continue
		}
		at++
		accents[accent.ref], accents[letter.ref] = "", text
		for _, r := range text {
			composed = append(composed, readRune{r: r, ref: letter.ref})
		}
	}
	return composed, accents
}

// accentPair is the accent and the letter that a character and the next one are, and the character they compose; "" for any
// other two.
func accentPair(painted map[int][]paintedGlyph, read []readRune, at int) (accent, letter readRune, text string) {
	if at+1 == len(read) || !read[at].single || !read[at+1].single || read[at+1].ref != (glyphRef{read[at].ref.page, read[at].ref.index + 1}) {
		return accent, letter, ""
	}
	accent, letter = read[at], read[at+1]
	glyphs := painted[accent.ref.page]
	mark := accentOver(glyphs, accent.ref.index)
	if mark == 0 {
		accent, letter = letter, accent
		mark = accentAfter(glyphs, accent.ref.index)
	}
	if mark == 0 || !unicode.IsLetter(letter.r) {
		return accent, letter, ""
	}
	return accent, letter, norm.NFC.String(accentBase(string(letter.r)) + string(mark))
}

// accentContext is how many characters before or after an accented letter the model's text must have there too.
const accentContext = 3

// besideInModel reports whether the model's text has a character behind the characters read before it, or before those that
// follow: a line of the contents ends in dots that the model does not have, and a letter after it may have an accent too.
func besideInModel(before []readRune, text string, after []readRune, model string) bool {
	last := before[max(len(before)-accentContext, 0):]
	next := after[:min(len(after), accentContext)]
	return strings.Contains(model, strings.ToLower(string(plainRunes(last))+text)) ||
		strings.Contains(model, strings.ToLower(text+string(plainRunes(next))))
}

func plainRunes(read []readRune) []rune {
	out := make([]rune, len(read))
	for index, c := range read {
		out[index] = c.r
	}
	return out
}

// accentAfter is the combining mark of a lone accent glyph painted over the glyph before it, and not over the one after it,
// or of a sign painted under it.
func accentAfter(glyphs []paintedGlyph, index int) rune {
	if under := markUnder(glyphs[index-1], glyphs[index]); under != 0 {
		return under
	}
	mark := accentMark(glyphs[index].text)
	if mark == 0 || accentOver(glyphs, index) != 0 {
		return 0
	}
	base, accent := glyphs[index-1], glyphs[index]
	overlap := min(accent.baseline[0]+accent.advance, base.baseline[0]+base.advance) - max(accent.baseline[0], base.baseline[0])
	if overlap <= min(accent.advance, base.advance)/2 || !sameBaseline(base, accent) {
		return 0
	}
	return mark
}

// readPlain is the read characters without hyphens, as the check compares them.
func readPlain(read []readRune) []rune {
	out := make([]rune, 0, len(read))
	for _, c := range read {
		if !isHyphen(c.r) {
			out = append(out, c.r)
		}
	}
	return out
}

// Alignment steps.
const (
	stepNone byte = iota
	stepMatch
	stepRespell
	stepDrop
)

// align is the alignment of spellLeaf: a table over model position i and the hyphens dropped so
// far d (the read position is i+d), each cell the fewest respellings that reach it.
func align(read []readRune, model []rune, caps []bool) map[glyphRef]string {
	n, drops := len(model), len(read)-len(model)
	if drops < 0 || drops > len(read)-len(readPlain(read)) || (n+1)*(drops+1) > maxSpellCells {
		return nil
	}
	width := drops + 1
	cost := make([]int, (n+1)*width)
	step := make([]byte, (n+1)*width)
	for index := range cost {
		cost[index] = -1
	}
	cost[0] = 0
	for i := 0; i <= n; i++ {
		for d := range width {
			alignCell(read, model, caps, cost, step, width, n, i, d)
		}
	}
	if cost[n*width+drops] <= 0 {
		return nil
	}
	return respellings(read, model, step, width, n, drops)
}

// alignCell relaxes the alignment's outgoing steps from the cell at (i, d).
func alignCell(read []readRune, model []rune, caps []bool, cost []int, step []byte, width, n, i, d int) {
	here := cost[i*width+d]
	if here < 0 || i+d >= len(read) {
		return
	}
	c := read[i+d]
	if d+1 < width && isHyphen(c.r) {
		relaxCell(cost, step, i*width+d+1, here, stepDrop)
	}
	if i == n {
		return
	}
	switch {
	case sameRune(c.r, model[i], caps, i):
		relaxCell(cost, step, (i+1)*width+d, here, stepMatch)
	case respellable(c, model[i]):
		relaxCell(cost, step, (i+1)*width+d, here+1, stepRespell)
	}
}

func relaxCell(cost []int, step []byte, cell, value int, how byte) {
	if cost[cell] < 0 || value < cost[cell] {
		cost[cell], step[cell] = value, how
	}
}

// respellings walks the alignment back from its end and collects the respelled glyphs.
func respellings(read []readRune, model []rune, step []byte, width, i, d int) map[glyphRef]string {
	out := map[glyphRef]string{}
	for i > 0 || d > 0 {
		switch step[i*width+d] {
		case stepDrop:
			d--
		case stepRespell:
			i--
			out[read[i+d].ref] = string(model[i])
		case stepMatch:
			i--
		default:
			return nil
		}
	}
	return out
}

// sameRune: a read character the check takes for the model's (no hyphen: the check drops those).
func sameRune(read, want rune, caps []bool, at int) bool {
	switch {
	case isHyphen(read):
		return false
	case read == want, read == unicode.ReplacementChar:
		return true
	default:
		return caps != nil && caps[at] && unicode.ToLower(read) == unicode.ToLower(want)
	}
}

// respellable: a glyph of one character standing for a model character that is no letter and no digit, where the
// font's name for the glyph, or a bitmap font's slot, is that character, or the glyph reads as no letter and no digit and Unicode's
// confusables make the two the same character (equal UTS #39 skeletons).
func respellable(read readRune, want rune) bool {
	if !read.single || read.r == want || read.r == unicode.ReplacementChar || !symbol(want) {
		return false
	}
	if read.turned && confusables.Turned(string(read.r), string(want)) { // ▲ on its side is ◀ (papers3/0726)
		return true
	}
	return read.named == string(want) || strings.ContainsRune(read.slots, want) || symbol(read.r) && confusables.Confusable(string(read.r), string(want))
}

func symbol(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsSpace(r) }
