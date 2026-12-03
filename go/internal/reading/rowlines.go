package reading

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
	if !ok {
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
