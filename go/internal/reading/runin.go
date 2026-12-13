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
	if titleSpans(block) != start || len(block.Content) == 0 {
		return nil
	}
	count := len(block.Content)
	block.TitleSpans, block.HasTitleSpans = int64(count), true
	if !block.HasTitleEntity {
		if heading, ok := e.titleHeadingForSpan(item, block.Content[:count]); ok && !e.runInHeading(block.Entity) {
			block.TitleEntity, block.HasTitleEntity = heading, true
		}
	}
	e.titleSlot(owner, page)
	return nil
}

// titleHeadingForSpan finds the run-in heading context for the observed title item or any math
// span already inside the run-in title span (such as a mixed text+math title).
func (e *Evidence) titleHeadingForSpan(item *FlowItem, title []*Span) (any, bool) {
	if heading, ok := e.titleHeading(item); ok {
		return heading, true
	}
	for _, span := range title {
		if span.Type == "math" {
			if heading, ok := e.titleHeadingFormula(span.Formula); ok {
				return heading, true
			}
		}
	}
	return nil, false
}

// titleHeading is the run-in heading context that set an item's formula: the collector holds the
// heading's context around the title (M.runin_begin), so a formula in the title records that
// context even when the visible title ships in the paragraph of another context (a proof's).
func (e *Evidence) titleHeading(item *FlowItem) (any, bool) {
	if item == nil || !item.RunInTitle {
		return nil, false
	}
	return e.titleHeadingFormula(item.Formula)
}

func (e *Evidence) titleHeadingFormula(formula any) (any, bool) {
	if formula == nil || e.input == nil {
		return nil, false
	}
	e.headingMathIndex()
	entity, ok := e.headingMath[formula]
	return entity, ok
}

// headingMathIndex builds, once, the title formulas of each run-in heading.
func (e *Evidence) headingMathIndex() {
	if e.headingMath != nil {
		return
	}
	e.headingMath = map[any]any{}
	runIn := map[any]bool{}
	for _, heading := range e.input.HeadingContexts {
		if heading.RunIn && heading.Entity != nil {
			runIn[heading.Entity] = true
		}
	}
	for _, record := range e.input.Maths {
		if record.Entity != nil && record.Formula != nil && runIn[record.Entity] {
			e.headingMath[record.Formula] = record.Entity
		}
	}
}

// runInHeading: the entity is a run-in heading context, so a block of that entity already
// names its heading. A following run-in heading with no body between them (papers3/0853's
// \subsection{The crystal $\mathcal B_X$} then \subsubsection{Definition of crystal}) ships
// the first title's math under the second heading's context: the formula's stamp renames the
// first heading to the second, so it never stamps the block. Asked only once a title formula
// named a heading, the scan of the heading contexts is short.
func (e *Evidence) runInHeading(entity any) bool {
	if entity == nil || e.input == nil {
		return false
	}
	for _, heading := range e.input.HeadingContexts {
		if heading.RunIn && equalValues(heading.Entity, entity) {
			return true
		}
	}
	return false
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
