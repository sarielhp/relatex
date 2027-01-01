package mathml

import "math"

// ReadTextSize is the size in sp in which TeX printed the letters of a formula that stand on its line in the size of its text; 0 for a
// formula with none, as a fraction of small digits, a sign in \scriptstyle or a script of nothing: their letters are smaller than it.
func ReadTextSize(root *Node, glyphs []PrintedGlyph) int64 {
	size := int64(0)
	for _, glyph := range textGlyphs(root, glyphs) {
		if size != 0 && size != glyph.SizeSP {
			return 0
		}
		size = glyph.SizeSP
	}
	return size
}

// ReadTextLine is the first of those letters when all of them have one size and stand on one line, else nil.
func ReadTextLine(root *Node, glyphs []PrintedGlyph) *PrintedGlyph {
	letters := textGlyphs(root, glyphs)
	for _, glyph := range letters {
		first := letters[0]
		if glyph.SizeSP != first.SizeSP || glyph.Page != first.Page || math.Abs(glyph.Y-first.Y) > sameLine {
			return nil
		}
	}
	if len(letters) == 0 {
		return nil
	}
	return &letters[0]
}

// textGlyphs are the printed letters of a formula that stand on its line in the size of its text.
func textGlyphs(root *Node, glyphs []PrintedGlyph) []PrintedGlyph {
	characters := formulaCharacters(root)
	if len(characters) > longestFormula || len(glyphs) > longestFormula {
		return nil
	}
	tokens := map[*Node]bool{}
	textTokens(root, tokens)
	var found []PrintedGlyph
	for index, at := range matchCharacters(characters, glyphs) {
		character := characters[index]
		if at >= 0 && tokens[character.token] && !hangs(character.token, character.text) {
			found = append(found, glyphs[at])
		}
	}
	return found
}
