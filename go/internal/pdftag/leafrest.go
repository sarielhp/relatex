package pdftag

import (
	"slices"
	"unicode"
)

// completeLeafText gives a text leaf (a table cell, a paragraph, a heading) the open glyphs painted
// right after its own that spell the rest of its text. Two glyphs the owners did not pair stayed
// open there: a header set turned a quarter ("SEQ" up the column), whose first glyph the table's
// geometry placed and whose later glyphs found no placement, read back its first letter only (papers6
// 0793); and the "s" after a virtual font's "ff" that ends a footnote's URL read back as "diff"
// (papers6 1334). Only a glyph that is open and equals the next character the leaf's text still
// lacks is given, one after the other from the leaf's last glyph, and only where the leaf's glyphs
// so far, in paint order, spell the start of its text: no glyph of another leaf is taken. It returns
// how many glyphs it gave.
func (t *tagger) completeLeafText(painted []paintedGlyph, leaves []string, decided []bool) int {
	read := map[string][]rune{}
	given := 0
	for index := 0; index < len(painted); index++ {
		leaf := leaves[index]
		if leaf == "" || !decided[index] || !t.spellsText(leaf) {
			continue
		}
		read[leaf] = append(read[leaf], unhyphened(normalized(painted[index].text))...)
		for next := index + 1; next < len(painted) && !decided[next]; next++ {
			text := unhyphened(normalized(painted[next].text))
			if len(text) == 0 || !continues(t.leafText[leaf], read[leaf], text) {
				break
			}
			leaves[next], decided[next] = leaf, true
			read[leaf] = append(read[leaf], text...)
			given++
			index = next
		}
	}
	return given
}

// spellsText reports whether a leaf's text is read back from its glyphs and checked: a table cell, a
// paragraph or a heading.
func (t *tagger) spellsText(leaf string) bool {
	role := t.roleOf(leaf)
	return role == "TH" || role == "TD" || textRoles[role]
}

// continues reports whether the characters have, then text, are the start of the leaf's text, a small
// capital matching the letter of either case as the text check does.
func continues(want expectedText, have, text []rune) bool {
	wanted := []rune(want.text)
	if len(have)+len(text) > len(wanted) {
		return false
	}
	for at, r := range append(append([]rune{}, have...), text...) {
		if r != wanted[at] && !(want.caps != nil && want.caps[at] && unicode.ToLower(r) == unicode.ToLower(wanted[at])) {
			return false
		}
	}
	return true
}

// unhyphened is the characters without the hyphens the text check drops from both sides.
func unhyphened(text []rune) []rune {
	return slices.DeleteFunc(text, isHyphen)
}
