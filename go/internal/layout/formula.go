package layout

import (
	"slices"

	"github.com/sarielhp/relatex/internal/nativetrace"
)

// A whole-formula /ActualText (decision 190): an equation tagged with its TeX source as ActualText over
// many glyphs (papers6/0571, 52 to 67 glyphs). MuPDF's structured text spreads that text over the glyphs,
// one character at each glyph's origin and the rest after the last one (135 characters), so no painted
// glyph's own Unicode matches any of it. The ActualText stands for the whole formula: it is one span's
// text, carried by the formula's first glyph (actual_text), and every glyph keeps its own Unicode, as a
// reader of the tagged PDF reads it (decision 148 drops the source's ActualText). The structured text's
// spread characters are replaced by those glyphs' own, so no glyph carries a string longer than its font
// gives it.

// formula is one multi-glyph /ActualText: its text, and each painted glyph with the characters MuPDF's
// structured text spreads onto it (an unanchored companion mark's character joins the glyph before it).
type formula struct {
	text   string
	paints []*PaintGlyph
	spread []string
}

// wholeFormula is the formula an /ActualText over several glyphs makes, when its text has a character
// for each glyph of the trace; the last glyph takes the rest.
func wholeFormula(content *nativetrace.Node, recordOf map[*nativetrace.Node]*PaintGlyph) (formula, bool) {
	if kind, _ := content.Attr("type"); kind != "actualtext" {
		return formula{}, false
	}
	replacement, _ := content.Attr("txt")
	runes := []rune(replacement)
	glyphs := content.Descendants("g")
	if len(glyphs) < 2 || len(runes) < len(glyphs) {
		return formula{}, false
	}
	found := formula{text: replacement}
	for index, glyph := range glyphs {
		characters := string(runes[index : index+1])
		if index == len(glyphs)-1 {
			characters = string(runes[index:])
		}
		if record, anchored := recordOf[glyph]; anchored {
			found.paints, found.spread = append(found.paints, record), append(found.spread, characters)
		} else if len(found.spread) > 0 {
			found.spread[len(found.spread)-1] += characters
		}
	}
	return found, len(found.paints) > 0
}

// ownText is the text a painted glyph draws: its Unicode, not an ActualText replacement.
func ownText(paint *PaintGlyph) string {
	if paint.HasDrawnText {
		return paint.DrawnText
	}
	return paint.Text
}

// spreadMatch locates every glyph's spread characters in the original extraction.
// The remainder can precede the last glyph (papers6/1253).
func (f formula) spreadMatch(m measuredGlyphs) []glyphEdit {
	if edits := f.matchChains(m, f.spread); edits != nil {
		return edits
	}
	last := len(f.spread) - 1
	rest := []rune(f.spread[last])
	if last == 0 || len(rest) < 2 {
		return nil
	}
	early := slices.Clone(f.spread)
	early[last-1] += string(rest[:len(rest)-1])
	early[last] = string(rest[len(rest)-1:])
	return f.matchChains(m, early)
}

func (f formula) matchChains(m measuredGlyphs, spread []string) []glyphEdit {
	var edits []glyphEdit
	taken := map[int]bool{}
	differs := false
	for index, paint := range f.paints {
		found, ok := m.chainOf(paint, spread[index], taken)
		own := []rune(ownText(paint))
		if !ok || len(own) > len(found.spelled) {
			return nil
		}
		differs = differs || string(own) != spread[index]
		for offset, pos := range found.spelled {
			edit := glyphEdit{start: pos, end: pos + 1}
			if offset < len(own) {
				g := copyGlyph(m.glyphs[pos])
				g.Text = string(own[offset])
				if index == 0 && offset == 0 {
					g.ActualText, g.HasActualText = f.text, true
				}
				edit.replacement = measuredGlyphs{[]*Glyph{g}, m.flags[pos : pos+1]}
			}
			taken[pos] = true
			edits = append(edits, edit)
		}
		for _, pos := range found.spaces {
			taken[pos] = true
			edits = append(edits, glyphEdit{start: pos, end: pos + 1})
		}
	}
	if !differs {
		return nil
	}
	return edits
}

// chain is the structured records one painted glyph's spread characters take: the ones that spell
// them, and the synthetic spaces MuPDF's structured text put between them.
type chain struct {
	spelled, spaces []int
}

// chainOf is the first untaken structured record at the paint's origin, in its font, that starts the
// characters the structured text spreads onto it, with the records after it that spell the rest.
func (m measuredGlyphs) chainOf(paint *PaintGlyph, characters string, taken map[int]bool) (chain, bool) {
	font := paintFont(paint.Font)
	for index, record := range m.glyphs {
		if taken[index] || record.Font != font ||
			firstCharacter(record.Text) != firstCharacter(characters) ||
			!withinPair(record.Baseline, paint.Baseline) {
			continue
		}
		if found, ok := m.spells(index, characters, paint, taken); ok {
			return found, true
		}
	}
	return chain{}, false
}

// spells: the records from index, none taken, spell characters one rune each, a synthetic space
// between them left out.
func (m measuredGlyphs) spells(index int, characters string, paint *PaintGlyph, taken map[int]bool) (chain, bool) {
	found := chain{}
	records, flags := m.glyphs, m.flags
	position := index
	for _, character := range characters {
		for position < len(records) && !taken[position] && string(character) != " " && records[position].Text == " " &&
			position < len(flags) && flags[position]&syntheticFlag != 0 {
			found.spaces = append(found.spaces, position)
			position++
		}
		if position >= len(records) || taken[position] || records[position].Text != string(character) ||
			(position != index && !continuation(records[position], paint)) {
			return chain{}, false
		}
		found.spelled = append(found.spelled, position)
		position++
	}
	return found, true
}
