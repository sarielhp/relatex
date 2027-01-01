package mathml

import "slices"

// axisHeight is how far TeX's math axis, on which an array is centred, lies above the line, in the size of the letters.
const axisHeight = 0.25

// rowWithoutLetters finds a row without a character on its line by a fraction or an array in it; last is -1 where it does not stand under the
// last row found, before.
func (r *arrayReader) rowWithoutLetters(row *Node, above []printedRow, before int) printedRow {
	found := r.fractionRow(row, above)
	if found.last < 0 {
		found = r.nestedRow(row)
	}
	if found.last >= 0 && before >= 0 && !found.follows(above[before]) {
		return printedRow{last: -1}
	}
	return found
}

// nestedRow finds a row that holds nothing on its line but one array read before, as the lines of an aligned under a line of a multline
// (papers6/1455): the line lies under the middle of the array; last is -1 for any other row.
func (r *arrayReader) nestedRow(row *Node) printedRow {
	var array *Node
	arrays := 0
	eachPath(row, func(node *Node, _ string) {
		if _, read := r.edges[node]; read && array == nil {
			array = node
		}
		if node.Name == "mtable" && node != array && (array == nil || !holds(array, node)) {
			arrays++
		}
	})
	if array == nil || arrays > 0 {
		return printedRow{last: -1}
	}
	found := printedRow{first: len(r.glyphs), last: -1}
	for index, character := range r.characters {
		at := r.matched[index]
		if !slices.Contains(character.rows, row) {
			continue
		}
		if character.rows[len(character.rows)-1] == row {
			return printedRow{last: -1} // a sign beside the array
		}
		if at >= 0 {
			found.first, found.last = min(found.first, at), max(found.last, at)
			found.page, found.size = r.glyphs[at].Page, max(found.size, r.glyphs[at].Size)
		}
	}
	edges := r.edges[array]
	found.y = float64((edges[0]+edges[1])/2) + float64(axisHeight*found.size)
	return found
}

// holds is whether an element lies in another.
func holds(outer, inner *Node) bool {
	return slices.ContainsFunc(outer.Elements(), func(part *Node) bool { return part == inner || holds(part, inner) })
}
