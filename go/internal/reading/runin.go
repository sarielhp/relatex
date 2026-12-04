package reading

// A run-in heading's title (decision 088, amendment 1): the collector marks the glyphs of the
// title it sets at the start of the next paragraph (runin_title); the block records how many of
// its first spans are the title (title_spans), and no span joins title and body.

// observeTitled observes an item and, when it belongs to a run-in title, extends the title of the
// block it went into, as long as every span before it is the title's.
func (e *Evidence) observeTitled(item *FlowItem, owner *FlowCandidate, page any) error {
	if !item.RunInTitle {
		return e.observeItem(item, owner, page)
	}
	part := e.readingPartition(owner)
	before, start := e.lastBlocks[part], 0
	if before != nil {
		start = len(before.Content)
	}
	if err := e.observeItem(item, owner, page); err != nil {
		return err
	}
	block := e.lastBlocks[part]
	if block == nil {
		return nil
	}
	if before == nil || before.ID != block.ID {
		start = 0
	}
	if titleSpans(block) == start {
		if count := len(block.Content); count > 0 {
			block.TitleSpans, block.HasTitleSpans = int64(count), true
			if heading, ok := e.titleHeading(item); ok {
				block.TitleEntity, block.HasTitleEntity = heading, true
			}
			e.titleSlot(owner, page)
		}
	}
	return nil
}

// titleHeading is the run-in heading context that set an item's formula: the collector holds the
// heading's context around the title (M.runin_begin), so a formula in the title records that
// context even when the visible title ships in the paragraph of another context (a proof's).
func (e *Evidence) titleHeading(item *FlowItem) (any, bool) {
	if !item.RunInTitle || item.Formula == nil || e.input == nil {
		return nil, false
	}
	if e.headingMath == nil {
		e.headingMath = map[any]any{}
		runIn := map[any]bool{}
		for _, heading := range e.input.HeadingContexts {
			if heading.RunIn {
				runIn[heading.Entity] = true
			}
		}
		for _, record := range e.input.Maths {
			if runIn[record.Entity] {
				e.headingMath[record.Formula] = record.Entity
			}
		}
	}
	entity, ok := e.headingMath[item.Formula]
	return entity, ok
}

// titleSlot remembers that the active flow item is its block's run-in title, so its glyphs belong
// to the title (SlotBlocks).
func (e *Evidence) titleSlot(owner *FlowCandidate, page any) {
	number, ok := page.(int64)
	if !ok {
		return
	}
	if e.titleSlots == nil {
		e.titleSlots = map[SlotKey]bool{}
	}
	e.titleSlots[SlotKey{asInt(owner.Owner), e.activeSlot, number}] = true
}

// TitleSuffix marks a slot block that is a run-in title (SlotBlocks): the glyph owners give its
// glyphs the title, the tagged PDF its H.
const TitleSuffix = "#title"

// titleSpans is how many of a block's first spans are its run-in title.
func titleSpans(block *Block) int {
	if !block.HasTitleSpans {
		return 0
	}
	return int(block.TitleSpans)
}

// titleEdge: the item would start the body right after the block's run-in title, so it must not
// join the title's last span.
func titleEdge(block *Block, item *FlowItem) bool {
	count := titleSpans(block)
	return count > 0 && count == len(block.Content) && !item.RunInTitle
}
