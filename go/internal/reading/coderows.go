package reading

import (
	"maps"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/structure"
)

// Code whose lines are numbered in the margin (lineno's \internallinenumbers, papers4/1081): TeX read the lines again as
// one paragraph of the box around them, a row for each, with the row's number set behind it. papersource/numberedcode.go
// finds the rows; the reading makes them a listing: a structure of role code that holds a block for each row, its
// number first.

// CodeRow is one row of numbered code: the flow items of its number (0 for a row without one) and the number.
type CodeRow struct {
	First, Last int64
	Number      string
}

// CodeRows are the rows of numbered code that start at a flow item: the last holds the item, those before it only their
// number (blank lines).
type CodeRows map[SlotKey][]CodeRow

// AddCode makes the flow owner a listing of numbered rows and returns its context: starts are its rows by the item each
// starts at, ends the blank rows after its last item, by that item.
func (in *StreamInput) AddCode(owner *FlowCandidate, starts, ends CodeRows) int64 {
	entity, contexts := int64(0), map[any]ContextRecord{}
	for _, context := range in.Contexts {
		entity = max(entity, asInt(context.Entity))
		contexts[context.Entity] = context
	}
	entity++
	// A paragraph holds no structure: the listing stands beside it, as those the collector records do.
	parent := owner.Entity
	for contexts[parent].Role == "paragraph" {
		parent = contexts[parent].Parent
	}
	in.Contexts = append(in.Contexts, ContextRecord{Entity: entity, Parent: parent, Role: "code"})
	in.structure.Contexts = append(slices.Clone(in.structure.Contexts),
		structure.ContextRecord{Entity: entity, Parent: asInt(parent), Role: "code", ValidEntity: true, ValidParent: true})
	owner.Role, owner.Entity = "code", entity
	if in.CodeStarts == nil {
		in.CodeStarts, in.CodeEnds = CodeRows{}, CodeRows{}
	}
	maps.Copy(in.CodeStarts, starts)
	maps.Copy(in.CodeEnds, ends)
	return entity
}

// openCodeRows starts a block for the row the item opens, after one for each blank row before it, and reads its number. It tells
// whether the item opens a row.
func (e *Evidence) openCodeRows(owner *FlowCandidate, page any) (bool, error) {
	id, _ := owner.Owner.(int64)
	rows := e.input.CodeStarts[SlotKey{Owner: id, Slot: e.activeSlot}]
	for _, row := range rows {
		if err := e.readCodeNumber(owner, row, page); err != nil {
			return false, err
		}
	}
	return len(rows) > 0, nil
}

// endBlankLines ends the line of code read last as many times more as blank lines come before the one that opens: code
// has no line without a text of its own, and a line's text is all a listing's outputs join. In a cell, breakCellCode does.
func (e *Evidence) endBlankLines(owner *FlowCandidate) {
	id, _ := owner.Owner.(int64)
	blank := e.input.CodeBlanks[SlotKey{Owner: id, Slot: e.activeSlot}]
	last := e.lastBlocks[e.readingPartition(owner)]
	if blank == 0 || truthy(e.activeCell) || last == nil || !equalValues(last.Entity, owner.Entity) {
		return
	}
	ends := strings.Repeat("\n", blank)
	if span := lastSpan(last); span != nil && span.Type == "text" && !span.LineBreak {
		span.Text += ends
		return
	}
	span := &Span{Type: "text", Text: ends, HasText: true}
	e.origins[span] = e.tableOrigin()
	push(last, span)
}

// openLine starts the line the item opens: a row of numbered code, or a line of a box or of a small page.
func (e *Evidence) openLine(owner *FlowCandidate, item *FlowItem, page any) error {
	e.endBlankLines(owner)
	opened, err := e.openCodeRows(owner, page)
	if err != nil || opened {
		return err
	}
	e.breakRow(owner, e.activeSlot)
	e.breakCellCode(owner)
	e.breakParagraph(owner, item, e.activeSlot)
	return nil
}

// closeCodeRows reads the blank rows after the last item of the code.
func (e *Evidence) closeCodeRows(owner *FlowCandidate, page any) error {
	id, _ := owner.Owner.(int64)
	for _, row := range e.input.CodeEnds[SlotKey{Owner: id, Slot: e.activeSlot}] {
		if err := e.readCodeNumber(owner, row, page); err != nil {
			return err
		}
	}
	return nil
}

func (e *Evidence) readCodeNumber(owner *FlowCandidate, row CodeRow, page any) error {
	delete(e.lastKeys, e.readingPartition(owner))
	if row.First == 0 {
		return nil
	}
	active := e.activeSlot
	defer func() { e.activeSlot = active }()
	for slot := row.First; slot <= row.Last; slot++ {
		item := owner.Items[slot-1].Clone()
		item.Space, item.HasSpace = "", true
		e.activeSlot = slot
		if err := e.observeTitled(item, owner, page); err != nil {
			return err
		}
		e.recordSlot(owner, page)
	}
	return nil
}

// numberedLines are the blocks of the rows, by the number each prints: that of the row's first number item.
func (e *Evidence) numberedLines() map[string][]*Block {
	numbers := map[SlotKey]string{}
	for _, rows := range []CodeRows{e.input.CodeStarts, e.input.CodeEnds} {
		for key, list := range rows {
			for _, row := range list {
				numbers[SlotKey{Owner: key.Owner, Slot: row.First}] = row.Number
			}
		}
	}
	lines := map[string][]*Block{}
	for key, block := range e.slotBlocks {
		if number := numbers[SlotKey{Owner: key.Owner, Slot: key.Slot}]; number != "" {
			lines[number] = append(lines[number], block)
		}
	}
	return lines
}

// resolveCodeLabels binds the labels whose value is the number of a line of code to that line, where one line of the
// document prints the number.
func (e *Evidence) resolveCodeLabels() error {
	if len(e.input.CodeLabels) == 0 {
		return nil
	}
	lines, known := e.numberedLines(), map[any]bool{}
	for _, label := range e.input.Labels {
		known[label.Name] = true
	}
	for _, label := range e.input.CodeLabels {
		blocks := lines[label.Number]
		if known[label.Name] || len(blocks) != 1 {
			continue
		}
		if err := e.resolveTarget(&LabelRecord{Name: label.Name, Number: label.Number, HasNumber: true}, blocks[0]); err != nil {
			return err
		}
	}
	return nil
}

// CodeLabel is a label whose value the auxiliary file gives as the number of a line.
type CodeLabel struct{ Name, Number string }

// CodeSpaces is how many spaces the text of a candidate starts with.
func CodeSpaces(text string) int64 {
	return int64(len(text) - len(strings.TrimLeft(text, " ")))
}
