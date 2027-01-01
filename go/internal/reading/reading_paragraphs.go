package reading

import "strings"

func (e *Evidence) observeItems(owner *FlowCandidate, first, last int64, record FlowOccurrence) error {
	items := owner.Items[first-1 : last]
	// The retained ranges skip the tiny space glyph ocgx2 sets at a colour link's start
	// (its slot ships in no occurrence): the author's glue before the link rides on that
	// skipped item, so this range's first item carries it as its space, as plain hyperref
	// attaches it to the link's first glyph (books/0005 "visit \url{...}").
	if first > 1 && len(items) > 0 && items[0].Space == "" && e.neverShipped(owner, first-1, first-1) {
		if prev := owner.Items[first-2]; prev.Type == "text" && prev.Text != "" &&
			strings.TrimSpace(prev.Text) == "" && prev.Space != "" {
			carried := items[0].Clone()
			carried.Space, carried.HasSpace = prev.Space, true
			items = append([]*FlowItem{carried}, items[1:]...)
		}
	}
	for index, item := range items {
		e.activeTable = item.Table
		e.activeCell = item.TableCell
		e.activeSlot = first + int64(index)
		e.activeOwner = owner.Owner
		e.activeCopy = e.ownerUses[owner.Owner]
		e.placeInTable(record.Page)
		if err := e.openLine(owner, item, record.Page); err != nil {
			return err
		}
		if e.paragraphStarts[ruleKey{owner.Owner, e.activeSlot}] == paragraphLine {
			e.paragraphStart = true
			// The paragraph that starts is the next owner's: a numbered caption when that owner's context is one.
			if next, found := e.owners.Get(e.paragraphNext[ruleKey{owner.Owner, e.activeSlot}]); found && e.captionEntities[next.Entity] {
				e.captionStart = next.Entity
			}
		}
		// A numbered caption's own paragraph owner, read from its first item in a table cell, is that caption's paragraph (a
		// figure's \caption in a minipage of a cell, papers3/0776: no repack boundary names it).
		if first+int64(index) == 1 && item.TableCell != nil && e.captionEntities[owner.Entity] {
			e.paragraphStart, e.captionStart = true, owner.Entity
		}
		mark := e.lineMark(owner)
		if err := e.observeTitled(item, owner, record.Page); err != nil {
			return err
		}
		e.indentLine(owner, e.activeSlot, mark)
		e.recordSlot(owner, record.Page)
		e.paragraphStart = false
		e.captionStart = nil
		if err := e.closeCodeRows(owner, record.Page); err != nil {
			return err
		}
	}
	return nil
}

// paintedIntoBlock: a box holding only rules (a frame piece copied into each line of a
// listing) paints into the block it ships in; it does not interrupt that paragraph. A paragraph that
// prints such rules between the lines of material nested in it (a listing with a background colour
// inside a box: the box's paragraph holds one rule per listing line) reads them the same way: they
// are painted into the line before, and the paragraph goes on after them without a block of its own.
// The rules are flow items of the block they painted into: their slots are recorded there, or the
// block names no flow item and the native checks fail closed.
func (e *Evidence) paintedIntoBlock(owner *FlowCandidate, first, last int64, page any) (bool, error) {
	sizes := e.ruleSizes(owner, first, last)
	if sizes == nil {
		return false, nil
	}
	if handled, err := e.interleavedRule(owner, first, last, page, sizes); handled || err != nil {
		return handled, err
	}
	block := e.lastBlocks[e.readingPartition(owner)]
	if block == nil || (owner.Group == "paragraph" && !e.interruptedAt(owner, first)) {
		return false, nil
	}
	if err := e.recordRuleSlots(owner, first, sizes, page, block); err != nil {
		return false, err
	}
	if owner.Group == "paragraph" {
		e.ownerProgress.Set(owner.Owner, last)
	}
	return true, nil
}

// interruptedAt: the paragraph owner has read up to slot first-1 and the block read last belongs
// to other material, printed inside it.
func (e *Evidence) interruptedAt(owner *FlowCandidate, first int64) bool {
	id := owner.Owner
	progress, ok := e.ownerProgress.Get(id)
	previous, read := e.lastKeys[e.readingPartition(owner)]
	return ok && read && progress == first-1 && progress < int64(len(owner.Items)) && !equalValues(previous.owner, id)
}

// neverShipped: slots no page ever ships (a trial typesetting, as IEEEtran measures a
// biography) are absent, not reordered: the paragraph reads on, reported incomplete.
func (e *Evidence) neverShipped(owner *FlowCandidate, from, to int64) bool {
	if from > to {
		return false
	}
	if e.shipped == nil {
		e.shipped = map[any][]FlowOccurrence{}
		if e.input != nil {
			for _, row := range e.input.FlowOccurrences {
				e.shipped[row.Owner] = append(e.shipped[row.Owner], row)
			}
		}
	}
	for _, row := range e.shipped[owner.Owner] {
		if row.First <= to && row.Last >= from {
			return false
		}
	}
	return true
}

func (e *Evidence) readingPartition(owner *FlowCandidate) partition {
	if e.notes != nil {
		if note, found := e.notes.NoteForOwner(owner); found {
			return partition{"note", note}
		}
	}
	scope, scoped := e.scopes.partition(owner)
	if !scoped {
		if e.scopes.beside == nil {
			e.scopes.beside = e.besideText()
		}
		if e.scopes.beside[owner.Owner] {
			return partition{"beside", owner.Owner}
		}
	}
	return scope
}

func (e *Evidence) trackOwner(owner *FlowCandidate, first, last int64) error {
	id := owner.Owner
	part := e.readingPartition(owner)
	if previousID, ok := e.lastOwners[part]; ok && !equalValues(previousID, id) {
		previousOwner, _ := e.owners.Get(previousID)
		progress, _ := e.ownerProgress.Get(previousID)
		size := int64(len(previousOwner.Items))
		if previousOwner.Group == "paragraph" && progress != size && !e.neverShipped(previousOwner, progress+1, size) &&
			!e.strayCopy(owner) && !e.strayCopy(previousOwner) {
			e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "interleaved_reading_paragraph", Owner: previousID})
		}
	}
	e.lastOwners[part] = id
	previous, _ := e.ownerProgress.Get(id)
	if previous == int64(len(owner.Items)) {
		previous = 0
		e.ownerUses[id]++
	}
	if first != previous+1 && owner.Group == "paragraph" && !e.neverShipped(owner, previous+1, first-1) {
		return failure("Missing, reversed, or overlapping paragraph slots")
	}
	e.ownerProgress.Set(id, last)
	return nil
}
