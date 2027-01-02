package tablemodel

import (
	"math"
	"regexp"
	"slices"
)

// Space an author set in a cell beside its text (\quad, \hspace, a phantom, \hfill) prints nothing, and the page left it out: rows
// indented under another one stood in line with it (papers/0057). The glyphs say how far the text stands from the edge
// SideSpace gives it.

// CellIndent is that space, in sp: Left and Right beside every line of the text, First before its first line alone.
type CellIndent struct{ Left, Right, First float64 }

// Indent is the space printed beside the text of a cell in addition to SideSpace. A cell with a table or a picture has none: its text is
// not all that takes room; nor has a turned text, whose place its angle gives.
func (r *TableRecords) Indent(cell map[string]any) CellIndent {
	left, right := r.SideSpace(cell)
	room, printed := r.sides[cell["source_cell"]]
	if !printed || !wordsAlone(cell) || math.Min(left, right) < 0 || r.TurnOf(cell).Turned() {
		return CellIndent{}
	}
	if truthy(fetchOr(cell, "wrap", true)) {
		return CellIndent{First: beyondSlack(r.firstLineIndent(cell, room, left, right))}
	}
	switch fetchOr(cell, "alignment", "l") {
	case "l", "left":
		return CellIndent{Left: beyondSlack(room.left - left)}
	case "r", "right":
		return CellIndent{Right: beyondSlack(room.right - right)}
	case "c", "center":
		shift := (room.left - left) - (room.right - right)
		return CellIndent{Left: beyondSlack(shift), Right: beyondSlack(-shift)}
	}
	return CellIndent{}
}

var startSpace = regexp.MustCompile(`^(?:<math\b[^>]*>|<semantics>|<mrow>|<mstyle\b[^>]*>|<mpadded\b[^>]*>)*<(?:mspace|mphantom)\b`)

// SpaceBefore is whether a formula begins with a space or a phantom, which it has in every output already.
func SpaceBefore(mathml string) bool { return startSpace.MatchString(mathml) }

var endSpace = regexp.MustCompile(`(?:<mspace\b[^>]*>(?:</mspace>)?|</mphantom>|<mtext>(?:\x{a0}|&#xA0;|&nbsp;)</mtext>)(?:</(?:mrow|mstyle|mpadded)>)*(?:<annotation|</semantics>|</math>)`)

// SpaceAfter is whether a formula ends with one.
func SpaceAfter(mathml string) bool { return endSpace.MatchString(mathml) }

// PrintedRoom is the space in sp between the text of a cell of one line and the two sides of the cell; ok is false where the text is not
// all that the cell prints, or stands out of it.
func (r *TableRecords) PrintedRoom(cell map[string]any) (left, right float64, ok bool) {
	r.SideSpace(cell)
	room, printed := r.sides[cell["source_cell"]]
	if !printed || !wordsAlone(cell) || truthy(fetchOr(cell, "wrap", true)) || math.Min(room.left, room.right) < 0 || r.TurnOf(cell).Turned() {
		return 0, 0, false
	}
	return room.left, room.right, true
}

// beyondSlack is a space that is more than the inaccuracy of a printed place, else none.
func beyondSlack(space float64) float64 {
	if space <= sideRoomSlack {
		return 0
	}
	return space
}

// firstLineIndent is how far the first line of a paragraph begins behind the others. The place of a single line is no indent where the
// line stands in the middle or at the right of its cell; one that reaches beyond the cell begins where the author set it.
func (r *TableRecords) firstLineIndent(cell map[string]any, room sideRoom, left, right float64) float64 {
	if alignment := fetchOr(cell, "alignment", "l"); alignment != "l" && alignment != "left" {
		return 0
	}
	if r.starts == nil {
		r.starts = readLineStarts(r.Grid)
	}
	if starts := r.starts[cell["source_cell"]]; len(starts) > 1 {
		if slices.Max(starts[1:])-slices.Min(starts[1:]) > sideRoomSlack || math.Abs(room.left-left) > sideRoomSlack {
			return 0
		}
		return starts[0] - starts[1]
	}
	aside, behind := room.left-left, room.right-right
	if math.Abs(aside-behind) <= 2*sideRoomSlack || math.Abs(behind) <= sideRoomSlack {
		return 0
	}
	return aside
}

// readLineStarts reads where the lines of each cell begin on the page, in sp: a line is of signs at least lineStep of their size below the
// line before.
func readLineStarts(grid map[string]any) map[any][]float64 {
	starts, bases, sizes := map[any][]float64{}, map[any]float64{}, map[any]float64{}
	for fragment := range records(grid["native_fragments"]) {
		for glyph := range records(fragment["glyphs"]) {
			cell := glyph["cell"]
			at, _ := glyph["baseline_sp"].([]any)
			if cell == nil || len(at) != 2 || glyph["size_sp"] == nil {
				continue
			}
			sizes[cell] = math.Max(sizes[cell], number(glyph["size_sp"]))
			if len(starts[cell]) == 0 || number(at[1]) >= bases[cell]+float64(lineStep*sizes[cell]) {
				starts[cell], bases[cell] = append(starts[cell], number(at[0])), number(at[1])
			}
		}
	}
	return starts
}

// wordsAlone is whether a cell holds text and formulas and nothing else.
func wordsAlone(cell map[string]any) bool {
	for span := range records(cell["content"]) {
		if kind := span["type"]; kind != "text" && kind != "math" && kind != "reference" {
			return false
		}
	}
	return true
}
