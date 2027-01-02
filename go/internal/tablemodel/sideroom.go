package tablemodel

import (
	"iter"
	"math"
	"slices"
)

// LaTeX leaves \tabcolsep beside the text of a cell, but none where the preamble says @{}, or the space written there. The
// document records \tabcolsep for every cell, and the page left it: the ± of an @{}l@{} cell had no room and was cut off
// (papers4/1144). The printed glyphs say how much space there is.

// sideRoomSlack is how much less room, in sp, a cell has in print before its recorded space is doubted.
const sideRoomSlack = 32768

type sideRoom struct{ left, right float64 }

// sideSpaces are the printed rooms beside the text of a grid's cells, by source cell.
type sideSpaces map[any]sideRoom

// readSideSpaces reads the rooms from the grid's native fragments; a cell printed on several pages has the least of them.
func readSideSpaces(grid map[string]any) sideSpaces {
	spaces := sideSpaces{}
	fragments, _ := grid["native_fragments"].([]any)
	for fragment := range records(grid["native_fragments"]) {
		inks := cellInks(fragment)
		if len(fragments) == 1 {
			addNestedTables(inks, grid)
		}
		for row := range records(fragment["rows"]) {
			origin, _ := row["origin_sp"].([]any)
			if len(origin) != 2 {
				continue
			}
			for entry := range records(row["cells"]) {
				ink, printed := inks[entry["cell"]]
				if !printed || entry["left"] == nil || entry["width"] == nil {
					continue
				}
				left := number(origin[0]) + number(entry["left"])
				room := sideRoom{ink.left - left, left + number(entry["width"]) - ink.right}
				if known, again := spaces[entry["cell"]]; again {
					room = sideRoom{math.Min(room.left, known.left), math.Min(room.right, known.right)}
				}
				spaces[entry["cell"]] = room
			}
		}
	}
	return spaces
}

// cellInks are the left and right ends of the glyphs of each cell of a fragment.
func cellInks(fragment map[string]any) map[any]sideRoom {
	inks := map[any]sideRoom{}
	for glyph := range records(fragment["glyphs"]) {
		at, _ := glyph["baseline_sp"].([]any)
		if len(at) != 2 || glyph["cell"] == nil || glyph["width_sp"] == nil {
			continue
		}
		addInk(inks, glyph["cell"], number(at[0]), number(glyph["width_sp"]))
	}
	return inks
}

func addInk(inks map[any]sideRoom, cell any, left, width float64) {
	right := left + width
	if ink, known := inks[cell]; known {
		left, right = math.Min(left, ink.left), math.Max(right, ink.right)
	}
	inks[cell] = sideRoom{left, right}
}

// addNestedTables counts the rows of a table in a cell as ink of the cell: a nested table is as wide as its rows.
func addNestedTables(inks map[any]sideRoom, grid map[string]any) {
	for cell := range records(grid["cells"]) {
		for span := range records(cell["content"]) {
			nested, _ := span["grid"].(map[string]any)
			for _, row := range printedRows(nested) {
				origin, _ := row["origin_sp"].([]any)
				addInk(inks, cell["source_cell"], number(origin[0]), number(row["width"]))
			}
		}
	}
}

// printedRows are the rows of a table that have a place and a width.
func printedRows(grid map[string]any) []map[string]any {
	var rows []map[string]any
	for fragment := range records(grid["native_fragments"]) {
		for row := range records(fragment["rows"]) {
			if origin, _ := row["origin_sp"].([]any); len(origin) == 2 && row["width"] != nil && row["noalign"] != true {
				rows = append(rows, row)
			}
		}
	}
	return rows
}

// records are the objects of a list of the document.
func records(value any) iter.Seq[map[string]any] {
	list, _ := value.([]any)
	return func(yield func(map[string]any) bool) {
		for _, item := range list {
			if own, ok := item.(map[string]any); ok && !yield(own) {
				return
			}
		}
	}
}

// SideSpace is the space in sp the page keeps left and right of the text of a cell.
func (r *TableRecords) SideSpace(cell map[string]any) (left, right float64) {
	if r.sides == nil {
		r.sides = readSideSpaces(r.Grid)
	}
	return r.sides.of(cell)
}

// RecordedSpace is the space of SideSpace for a table whose cells give way to the page (a list as wide as it, Markdown): the recorded
// one for text that stands out of its cell, or for a paragraph of its own width in it.
func (r *TableRecords) RecordedSpace(cell map[string]any) (left, right float64) {
	left, right = r.SideSpace(cell)
	if left < 0 || truthy(fetchOr(cell, "wrap", true)) || withoutRoom(cell) {
		recorded := number(fetchOr(cell, "padding_sp", int64(0)))
		return recorded, recorded
	}
	return left, right
}

// of is the space in sp left and right of a cell's text: the recorded one, or where the print has less room, that. The text of a
// centred cell keeps its printed middle, and stands out at both sides of a cell narrower than itself (less than no space), as a
// longtable sets a caption wider than the table; one narrower than the table keeps its printed width. A paragraph cell, a cell with
// a picture in it, and one whose text stands out of it otherwise keep the recorded space. A paragraph keeps it too, but centred
// lines with less room at both sides are none: a \shortstack in a \makecell stands between two @{} (papers3/0829).
func (spaces sideSpaces) of(cell map[string]any) (left, right float64) {
	recorded := number(fetchOr(cell, "padding_sp", int64(0)))
	whole := recorded
	if withoutRoom(cell) {
		whole = 0
	}
	room, printed := spaces[cell["source_cell"]]
	if !printed || !textAlone(cell) {
		return whole, whole
	}
	narrow, wraps := math.Min(room.left, room.right), truthy(fetchOr(cell, "wrap", true))
	if math.Max(room.left, room.right) < -sideRoomSlack || wraps && ownWidth(cell, room, recorded) {
		return room.left, room.right
	}
	centred := slices.Contains([]any{"c", "center"}, fetchOr(cell, "alignment", "l"))
	if wraps && !(centred && math.Max(room.left, room.right) <= recorded-sideRoomSlack) || narrow < -sideRoomSlack || narrow > recorded-sideRoomSlack {
		return whole, whole
	}
	left, right = math.Max(room.left, 0), math.Max(room.right, 0)
	if !centred {
		return math.Min(recorded, left), math.Min(recorded, right)
	}
	wide := math.Min(recorded, math.Max(left, right))
	narrow = math.Max(wide-math.Abs(left-right), 0)
	if left > right {
		return wide, narrow
	}
	return narrow, wide
}

// withoutRoom is whether a cell is narrower than two times its recorded space, which is then not there: an empty cell between two @{}, or
// one with an italic letter that leans out of it, made its column wider than the print's (the truth tables of books/0014).
func withoutRoom(cell map[string]any) bool {
	width := number(fetchOr(cell, "width_sp", int64(0)))
	return width > 0 && width < 2*number(fetchOr(cell, "padding_sp", int64(0)))
}

// textAlone is whether a cell holds only what the ink is read of: text, formulas and tables.
func textAlone(cell map[string]any) bool {
	for span := range records(cell["content"]) {
		if kind := span["type"]; kind != "text" && kind != "math" && kind != "reference" && kind != "table_grid" {
			return false
		}
	}
	return true
}

// ownWidth is whether the lines TeX broke in a cell over several columns are a paragraph of its own width in the middle of the cell.
func ownWidth(cell map[string]any, room sideRoom, recorded float64) bool {
	return number(fetchOr(cell, "colspan", int64(1))) > 1 && fetchOr(cell, "alignment", "l") == "l" &&
		math.Min(room.left, room.right) > recorded+sideRoomSlack && math.Abs(room.left-room.right) <= 2*sideRoomSlack
}
