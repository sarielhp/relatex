package mathml

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// slash is the sign between the parts of a slanted fraction (\nicefrac), whose digits are smaller than the row they stand in.
const slash = "/"

// scriptLevel is the level of what an element holds, in an element of the level around: a style's own (\scriptstyle), or one more with a sign.
func scriptLevel(node *Node, around int) int {
	written := node.Attr("scriptlevel")
	level, err := strconv.Atoi(written)
	switch {
	case node.Name != "mstyle" || err != nil:
		return around
	case strings.HasPrefix(written, "+") || strings.HasPrefix(written, "-"):
		return around + level
	}
	return level
}

// rowSize is the size of most letters of the array in the largest style that a sign on the row's line is set in: the room of the row is
// stated in the size of the row, and not of the small digits of its fractions (books/0006, [3/16; −5/16]). It is one for the rows of a style,
// for the page has one size for them: TeX may take digits and letters from fonts of two sizes, and a row of zeros is no smaller there
// (papers5/1370). A slash counts where no letter has that style.
func (r *arrayReader) rowSize(row *Node) float64 {
	level := math.MaxInt
	r.onLine([]*Node{row}, func(character formulaCharacter, _ float64) { level = min(level, character.level) })
	letters, slashes := map[float64]int{}, map[float64]int{}
	r.onLine(r.rows, func(character formulaCharacter, size float64) {
		switch {
		case character.level != level:
		case character.onLine:
			letters[size]++
		default:
			slashes[size]++
		}
	})
	if len(letters) == 0 {
		letters = slashes
	}
	most := 0.0
	for size, count := range letters {
		if count > letters[most] || count == letters[most] && size > most {
			most = size
		}
	}
	return most
}

// onLine visits the letters and slashes on the lines of the rows, with their printed sizes.
func (r *arrayReader) onLine(rows []*Node, visit func(character formulaCharacter, size float64)) {
	for index, character := range r.characters {
		if at := r.matched[index]; at >= 0 && (character.onLine || character.slash) && slices.Contains(rows, character.rows[len(character.rows)-1]) {
			visit(character, r.glyphs[at].Size)
		}
	}
}
