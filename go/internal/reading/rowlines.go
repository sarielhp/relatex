package reading

import "unicode"

// spacingAccents are the spacing forms TeX may leave after a letter instead of composing the two:
// \c{s} sets a cedilla glyph beside its s (papers6/1147). A row cannot open at one of them when a
// letter stands before it; the accent's box paints under that letter.
var spacingAccents = map[rune]bool{'¸': true, '˛': true, 'ˇ': true, '˘': true}

// Rows of a box in a table cell: tabbing's rows, a box's rows set one under the other. Each row is
// a flow owner of its own (or the items of one owner's run), and the words of two rows would read
// as one line ("forI=1 tom doif violate"). The flow records, as a flow_row, the item that opens
// each row after the first with the row's leading width (its tab indent). The reading ends the
// line before that item with a line break span and keeps the indent in the span's table origin
// (tablemodel.LineIndentKey). The table's grid turns it into a line of the cell, or drops it when
// the cell wraps its lines (a p, m or b column).

// breakRow ends the line the item at slot continues, when the item opens a row. The line is the last
// span read: it must belong to the same table cell, or to no table at all (a row with no text of its
// own leaves the previous block to another flow), and no formula may be open. Outside a table the
// break is a line of the paragraph: the rows of a tabbing in an \fbox'd minipage stay lines.
func (e *Evidence) breakRow(owner *FlowCandidate, slot int64) {
	if e.pending != nil {
		return
	}
	indent, ok := e.rowIndents[ruleKey{owner.Owner, slot}]
	if !ok || accentOverlay(owner, slot, indent) {
		return
	}
	last := e.lastBlocks[e.readingPartition(owner)]
	if last == nil || last.Type == "display_math" {
		return
	}
	previous := lastSpan(last)
	if previous == nil || previous.LineBreak {
		return
	}
	origin := e.origins[previous]
	var prevTable, prevCell any
	if origin != nil {
		prevTable, prevCell = origin.Table, origin.Cell
	}
	if !equalValues(prevTable, e.activeTable) || !equalValues(prevCell, e.activeCell) {
		return
	}
	span := lineBreak()
	next := e.tableOrigin()
	if next == nil {
		next = &SpanOrigin{}
	}
	next.LineIndentSP, next.HasLineIndent = indent, true
	e.origins[span] = next
	push(last, span)
}

// accentOverlay: the row opens at a spacing accent after its letter, with a negative leading width.
// TeX sets an accent it cannot place in the list ahead of its base in an \accent vlist whose leading
// kern is -1000pt, so the collector records that box as a row; it paints under the letter before it
// and opens none (papers6/1147). A real line that starts with a spacing accent has no negative
// leading width and still breaks.
func accentOverlay(owner *FlowCandidate, slot, indent int64) bool {
	if indent >= 0 || slot < 2 || slot > int64(len(owner.Items)) {
		return false
	}
	item := owner.Items[slot-1]
	before := owner.Items[slot-2]
	if item == nil || before == nil || item.Type != "text" || before.Type != "text" {
		return false
	}
	chars := []rune(item.Text)
	if len(chars) != 1 || !spacingAccents[chars[0]] {
		return false
	}
	previous := []rune(before.Text)
	return len(previous) > 0 && unicode.IsLetter(previous[len(previous)-1])
}
