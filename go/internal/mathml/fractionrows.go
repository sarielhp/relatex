package mathml

import "slices"

// A row of an array that holds nothing but fractions has no character on its own line. TeX sets the two lines of a fraction at
// known heights above and below that line, so that they tell it (papers4/0942: the last row of a matrix).

// How far TeX sets the numerator above the line and the denominator below it, in font sizes, in a line of text and in a display
// (Appendix G, rule 15b: num2, denom2, num1 and denom1 of cmsy10).
const (
	textAbove, textBelow       = 0.394, 0.345
	displayAbove, displayBelow = 0.677, 0.686
	// tallFraction is the least distance of the lines of a display's fraction, in the size of its letters: 1.36, and 1.06 in a line of
	// text, whose letters are those of a script.
	tallFraction = 1.2
	// scriptShare is the size of the letters of a script.
	scriptShare = 0.7
)

// fractionPart is the numerator (0) or the denominator (1) of a fraction; frac is nil for none.
type fractionPart struct {
	frac *Node
	part int
}

// of is where a part of an element stands: on the line of a fraction's numerator or denominator, when the element is a fraction on
// the row's own line, or stands on such a line itself.
func (p fractionPart) of(node, part *Node, at int, onLine bool) fractionPart {
	switch {
	case onLine && node.Name == "mfrac" && at < 2:
		return fractionPart{node, at}
	case p.frac != nil && partOnLine(node, part, at):
		return p
	}
	return fractionPart{}
}

// fractionRow finds a row by the first fraction on its line that has a character on both its lines; last is -1 where none has. Its letters have the size
// of those of the rows before.
func (r *arrayReader) fractionRow(row *Node, before []printedRow) printedRow {
	lines, first, last := map[*Node][2]*PrintedGlyph{}, len(r.glyphs), -1
	var found *Node
	for index, character := range r.characters {
		at := r.matched[index]
		if at < 0 || !slices.Contains(character.rows, row) {
			continue
		}
		first, last = min(first, at), max(last, at)
		frac := character.over.frac
		if frac == nil || character.rows[len(character.rows)-1] != row {
			continue
		}
		both := lines[frac]
		if both[character.over.part] == nil {
			both[character.over.part] = &r.glyphs[at]
			lines[frac] = both
		}
		if found == nil && both[0] != nil && both[1] != nil {
			found = frac
		}
	}
	if found == nil || lines[found][0].Page != lines[found][1].Page {
		return printedRow{last: -1}
	}
	line := fractionLine(*lines[found][0], *lines[found][1])
	for _, other := range before {
		if other.last >= 0 {
			line.size = other.size
		}
	}
	return r.inked(line, first, last)
}

// fractionLine is the line a fraction stands on, by a character of its numerator and one of its denominator.
func fractionLine(over, under PrintedGlyph) printedRow {
	above, below, size := textAbove, textBelow, over.Size/scriptShare
	if under.Y-over.Y >= tallFraction*over.Size {
		above, below, size = displayAbove, displayBelow, over.Size
	}
	return printedRow{page: over.Page, y: over.Y + (under.Y-over.Y)*above/(above+below), size: size}
}
