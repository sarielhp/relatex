package reading

// FlowBlocks are the reading blocks by the flow items they hold, like SlotBlocks, except that
// an item whose block was later joined into another (an equation's number paragraph joined to its
// display) names the block that holds its spans now. report is the reading's typed report.
func (e *Evidence) FlowBlocks(report *Report) map[SlotKey]string {
	final, ids := map[*Span]string{}, map[string]bool{}
	index := func(blocks []*Block) {
		for _, block := range blocks {
			ids[block.ID] = true
			for _, sp := range block.Content {
				final[sp] = block.ID
			}
		}
	}
	if report != nil {
		index(report.Blocks)
		if report.Notes != nil {
			for _, blocks := range report.Notes.NoteBlocks {
				index(blocks)
			}
		}
	}
	result := make(map[SlotKey]string, len(e.slotBlocks))
	for key, block := range e.slotBlocks {
		if block.ID == "" {
			continue
		}
		result[key] = block.ID
		for _, sp := range block.Content {
			if holder, found := final[sp]; found && !ids[block.ID] {
				result[key] = holder
				break
			}
		}
	}
	return result
}

// SlotKey is a flow item as the glyph map records it on each glyph (decision 105): its owner, its
// slot and the page that shipped it.
type SlotKey struct{ Owner, Slot, Page int64 }

// recordSlot remembers the block a flow item went into: the tagged PDF binds each glyph to its
// block through the item it was typeset from. An item shipped twice on one page keeps its first
// block.
func (e *Evidence) recordSlot(owner *FlowCandidate, page any) {
	block := e.lastBlocks[e.readingPartition(owner)]
	number, ok := page.(int64)
	if block == nil || !ok {
		return
	}
	key := SlotKey{asInt(owner.Owner), e.activeSlot, number}
	if e.slotBlocks == nil {
		e.slotBlocks = map[SlotKey]*Block{}
	}
	if _, seen := e.slotBlocks[key]; !seen {
		e.slotBlocks[key] = block
	}
}

// SlotBlocks are the reading blocks' ids by the flow items they hold, once the report is made.
func (e *Evidence) SlotBlocks() map[SlotKey]string {
	result := make(map[SlotKey]string, len(e.slotBlocks))
	for key, block := range e.slotBlocks {
		if block.ID == "" {
			continue
		}
		if e.titleSlots[key] && titleSpans(block) > 0 {
			result[key] = block.ID + TitleSuffix
		} else {
			result[key] = block.ID
		}
	}
	return result
}
