package reading

// A line that TeX sets as a box, a caption of one line or \centerline{...}, holds the boxes typed in it: \mbox{...}, or the number
// that \cite prints. The collector gives each box an owner of its own, so the line comes as "Results of [", "1" and "] on the data". They are
// one line of text, not three paragraphs. An inner box is packed before the box around it: its owner has the lower number, though it is
// printed later. Lines set one after the other have rising numbers, and stay lines; so does a box that opens a line, for nothing tells it from one.

// innerBoxes is how many boxes at most are looked at behind one for the box around it.
const innerBoxes = 512

// continuesBoxedLine reports whether owner is a box inside the line that the last block was read from, or the rest of that line behind one.
func (e *Evidence) continuesBoxedLine(last *Block, previousID any, owner *FlowCandidate) bool {
	if last == nil || last.Type == "display_math" || truthy(e.activeTable) || e.paragraphStart || opensWithLabel(owner) || owner.leadingLabel != nil {
		return false
	}
	previous, ok := e.owners.Get(previousID)
	if !ok || !boxedText(previous) || !boxedText(owner) || previous.Role != owner.Role || !equalValues(previous.Entity, owner.Entity) || holdsTable(last) {
		return false
	}
	id := intOf(owner.Owner)
	if e.printedInto(id, e.activeSlot-1, last) {
		return true
	}
	for around := id + 1; around <= id+innerBoxes; around++ {
		if host, found := e.owners.Get(any(around)); found && boxedText(host) {
			if progress, _ := e.ownerProgress.Get(host.Owner); e.printedInto(around, progress, last) {
				return true
			}
		}
	}
	return false
}

// boxedText: a box of text; the label of an item and the parts of a tabbing are joined by rules of their own.
func boxedText(owner *FlowCandidate) bool {
	return (owner.Group == "hbox" || owner.Group == "adjusted_hbox") && !owner.ItemLabel
}

// printedInto reports whether the item of a box went into the block, on the page the block was read from last.
func (e *Evidence) printedInto(owner, slot int64, block *Block) bool {
	if slot < 1 || len(block.Pages) == 0 {
		return false
	}
	page, known := block.Pages[len(block.Pages)-1].(int64)
	return known && e.slotBlocks[SlotKey{owner, slot, page}] == block
}
