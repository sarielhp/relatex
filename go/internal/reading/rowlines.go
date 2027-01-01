package reading

import (
	"slices"
	"strings"
	"unicode"
)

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

// lineStart is what opens a line at a flow item inside its owner.
type lineStart uint8

const (
	noLine        lineStart = iota
	paragraphLine           // a paragraph (slot_fact paragraph_boundary)
	forcedLine              // the author's \\ or \newline (slot_fact forced_line)
)

// breakParagraph ends the line before the item at slot when the item starts a paragraph inside the paragraph being
// read: the paragraphs of a small page (minipage, \parbox) TeX read again with the text around it, one for each line
// the author ends with \\ in flushleft, center or \epigraph; and before an item that opens a line after the author's \\
// or \newline. The words of two would read as one line. A line TeX broke by itself starts no paragraph and gets no break; nor do a
// picture, which is no line of words, the words after it unless the author ended its line, the paragraphs of a table's cell, which the
// grid keeps, and the words after the table, a heading, whose lines are joined as headings are, or a line of code.
func (e *Evidence) breakParagraph(owner *FlowCandidate, item *FlowItem, slot int64) {
	start := e.paragraphStarts[ruleKey{owner.Owner, slot}]
	if start == noLine || e.pending != nil || truthy(e.activeTable) && start != forcedLine || item.Type == "image" ||
		owner.Role == "section" || owner.Role == "code" {
		return
	}
	part := e.readingPartition(owner)
	last := e.lastBlocks[part]
	if last == nil || last.Type == "display_math" || !equalValues(e.lastKeys[part].owner, owner.Owner) {
		return
	}
	printed := func(span *Span) bool { return span.Type != "text" || strings.TrimSpace(span.Text) != "" }
	if !slices.ContainsFunc(last.Content, printed) {
		return
	}
	previous := lastSpan(last)
	if previous.LineBreak || previous.Type == "image" && start != forcedLine || !e.inActiveCell(previous) {
		return
	}
	span := lineBreak()
	if truthy(e.activeTable) {
		e.origins[span] = e.tableOrigin()
	}
	push(last, span)
}

// inActiveCell: the item being read stands in the same cell of the same table as the span, or neither in a table.
func (e *Evidence) inActiveCell(span *Span) bool {
	origin := e.origins[span]
	if origin == nil || !truthy(origin.Table) {
		return !truthy(e.activeTable)
	}
	return equalValues(origin.Table, e.activeTable) && equalValues(origin.Cell, e.activeCell)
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

// indentStep is one level of a line's indent: two em spaces, real text of the line, so that it is seen, copied and
// reported by a screen reader as the indentation of a listing's line is.
const indentStep = "\u2003\u2003"

// lineMark is where the reading stands before an item: the last block, how many spans it has and how much text its
// last span.
type lineMark struct {
	block *Block
	spans int
	text  int // the length of the last span's text
}

func (e *Evidence) lineMark(owner *FlowCandidate) lineMark {
	block := e.lastBlocks[e.readingPartition(owner)]
	if block == nil {
		return lineMark{}
	}
	mark := lineMark{block: block, spans: len(block.Content)}
	if last := lastSpan(block); last != nil {
		mark.text = len(last.Text)
	}
	return mark
}

// indentLine puts the indent of the line the item starts before the first span the item added, or a tab separator
// before a further part of a tabbing row. The code of a listing's line starts with the spaces of its columns, as part
// of its first text, behind the line's number where one is printed; a number of the same style shares its span with the code.
func (e *Evidence) indentLine(owner *FlowCandidate, slot int64, before lineMark) {
	moved := e.joinLineHead(owner, before)
	id, numbered := owner.Owner.(int64)
	if !numbered {
		return
	}
	line := SlotKey{Owner: id, Slot: slot}
	if tabs := e.input.LineTabs[line]; tabs > 0 {
		e.insertTabGap(owner, before, moved, tabs)
		return
	}
	text := strings.Repeat(indentStep, e.input.LineLevels[line]) + e.codeIndent(line)
	if text == "" {
		return
	}
	after := e.lineMark(owner)
	at := 0
	if after.block == before.block {
		at = before.spans
		if last := lastSpan(after.block); at == after.spans && after.text > before.text {
			last.Text = last.Text[:before.text] + text + last.Text[before.text:]
			return
		}
	}
	if after.block == nil || at >= after.spans {
		return
	}
	first := after.block.Content[at]
	if e.input.CodeIndents[line] > 0 && first.Type == "text" && !first.LineBreak && !first.HasExternalLink && !first.HasDecoration && !first.HasScript {
		first.Text = text + first.Text
		return
	}
	span := &Span{Type: "text", Text: text, HasText: true}
	e.origins[span] = e.tableOrigin()
	after.block.Content = slices.Insert(after.block.Content, at, span)
}

// canJoinTabbingRow reports whether owner is another field of the tabbing row currently open in last.
func (e *Evidence) canJoinTabbingRow(last *Block, previousID any, owner *FlowCandidate) bool {
	if last == nil || last.Type == "display_math" || len(e.input.LineJoins) == 0 {
		return false
	}
	prev, ok1 := previousID.(int64)
	curr, ok2 := owner.Owner.(int64)
	if !ok1 || !ok2 {
		return false
	}
	row := e.input.LineJoins[curr]
	return row != 0 && row == e.input.LineJoins[prev]
}

// startsTabPart reports whether the active flow item opens a further part of a tabbing row.
func (e *Evidence) startsTabPart() bool {
	id, numbered := e.activeOwner.(int64)
	return numbered && e.input.LineTabs[SlotKey{Owner: id, Slot: e.activeSlot}] > 0
}

// insertTabGap puts a tab-gap span before the first span added by a further part of a tabbing row, dropping any space
// the collector attached ahead of the part's box so the part starts cleanly at its tab stop.
func (e *Evidence) insertTabGap(owner *FlowCandidate, before lineMark, moved, tabs int) {
	after := e.lineMark(owner)
	at := moved
	if after.block == before.block {
		at = before.spans
	}
	if after.block == nil || at == 0 || at >= after.spans {
		return
	}
	gap := strings.Repeat("\t", tabs)
	first := after.block.Content[at]
	if first.Type == "text" && first.Style == nil && first.Text == " " && at+1 < after.spans {
		first.Text = gap
		return
	}
	if (first.Type == "text" || first.Type == "reference") && !first.LineBreak && strings.HasPrefix(first.Text, " ") {
		first.Text = strings.TrimLeft(first.Text, " ")
	}
	span := &Span{Type: "text", Text: gap, HasText: true}
	e.origins[span] = e.tableOrigin()
	after.block.Content = slices.Insert(after.block.Content, at, span)
}

// codeIndent is the spaces a line of code starts with. The cell of a table is no listing and joins the spaces of its text to
// one: there they are em spaces, one for two columns, as the indents of a box's rows in a cell are.
func (e *Evidence) codeIndent(line SlotKey) string {
	columns := int(e.input.CodeIndents[line])
	if truthy(e.activeCell) {
		return strings.Repeat("\u2003", (columns+1)/2)
	}
	return strings.Repeat(" ", columns)
}

// HeadRow is the indent of the flow row papersource/tabbing.go adds for a tabbing line that starts with a formula where
// each line is a paragraph of its own: the formula had been read into the line before.
const HeadRow = -1

// joinLineHead: a line of a box that opens with formulas had them read into the block of the line before, after its
// break, and its text starts a block of its own. The formulas are that line's head: they move to the block with the
// rest of it, and a break that only set them apart (HeadRow) goes. It returns how many head spans were moved.
func (e *Evidence) joinLineHead(owner *FlowCandidate, before lineMark) int {
	after := e.lineMark(owner)
	if before.block == nil || after.block == before.block || after.block == nil {
		return 0
	}
	moved := 0
	id, _ := owner.Owner.(int64)
	if spans := before.block.Content; owner.Group == "hbox" && e.input.LineOwners[id] {
		if at := lineHead(spans); at > 0 {
			moved = len(spans) - at
			after.block.Content = slices.Concat(spans[at:], after.block.Content)
			before.block.Content = spans[:at]
			e.moveHeadSlots(id, spans[at:], before.block, after.block)
		}
	}
	last := lastSpan(before.block)
	if origin := e.origins[last]; last != nil && last.LineBreak && origin != nil && origin.HasLineIndent && origin.LineIndentSP == HeadRow {
		before.block.Content = before.block.Content[:len(before.block.Content)-1]
	}
	return moved
}

// lineHead is where the formulas after a block's last line break start, 0 when anything else or no formula follows it.
func lineHead(spans []*Span) int {
	at, formula := len(spans), false
	for at > 0 && !spans[at-1].LineBreak && (spans[at-1].Type == "math" || strings.TrimSpace(spans[at-1].Text) == "") {
		at--
		formula = formula || spans[at].Type == "math"
	}
	if !formula || at == 0 || !spans[at-1].LineBreak {
		return 0
	}
	return at
}

// moveHeadSlots records the flow items of the formulas in head, which stand before the line owner id, under the block
// the formulas moved to.
func (e *Evidence) moveHeadSlots(id int64, head []*Span, from, to *Block) {
	moved := map[any]bool{}
	for _, span := range head {
		if span.Type == "math" {
			moved[span.Formula] = true
		}
	}
	for owner := id - 1; owner > 0 && len(moved) > 0; owner-- {
		row, found := e.owners.Get(owner)
		if !found || len(row.Items) == 0 || row.Items[0].Type != "math" || !moved[row.Items[0].Formula] {
			continue
		}
		delete(moved, row.Items[0].Formula)
		for slot := range row.Items {
			for _, page := range from.Pages {
				number, _ := page.(int64)
				if key := (SlotKey{owner, int64(slot) + 1, number}); e.slotBlocks[key] == from {
					e.slotBlocks[key] = to
				}
			}
		}
	}
}
