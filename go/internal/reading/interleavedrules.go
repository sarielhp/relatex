package reading

import "slices"

// A minipage containing a ruled algorithm[H] sits inside an enclosing paragraph whose collection
// overwrites the rules' box owner (tex/relatex-flow.lua), so all rules of one or more minipages
// share a single main-partition owner while their captions and lines stay in their float or
// caption partitions. Each rule-only occurrence is still emitted in printed order: rules after a
// float or caption paint into the block just read there, rules opening a float the owner returns
// inside join that float, and a run spanning two algorithms splits between them.
func (e *Evidence) interleavedRule(owner *FlowCandidate, first, last int64, page any, sizes [][]any) (bool, error) {
	if owner.Group != "paragraph" || e.input == nil || !e.progressAt(owner, first) {
		return false, nil
	}
	idx := e.findRuleOccurrence(owner.Owner, first, last, page)
	if idx < 0 {
		return false, nil
	}
	part := e.readingPartition(owner)
	prevPart, hasPrev := e.neighborPartition(idx-1, page)
	nextPart, hasNext := e.neighborPartition(idx+1, page)
	prevForeign := hasPrev && prevPart != part && isFloatOrCaption(prevPart) && e.lastBlocks[prevPart] != nil
	nextForeign := hasNext && nextPart != part && isFloatOrCaption(nextPart) && e.ownerReturnsAfter(owner.Owner, idx, nextPart)

	switch {
	case prevForeign && nextForeign && nextPart != prevPart && last > first:
		return e.splitRuleRun(owner, first, last, page, sizes, prevPart, nextPart)
	case prevForeign:
		err := e.recordRuleSlots(owner, first, sizes, page, e.lastBlocks[prevPart])
		if err == nil {
			e.advanceRuleOwner(owner, last)
		}
		return err == nil, err
	case nextForeign && nextPart.kind == "float" && e.floatScopeReady(owner, nextPart.id):
		if e.interruptedAt(owner, first) && e.lastBlocks[part] != nil && last > first {
			return e.splitRuleRun(owner, first, last, page, sizes, part, nextPart)
		}
		e.advanceRuleOwner(owner, last)
		err := e.emitRuleBlock(owner, first, sizes, page, nextPart)
		return err == nil, err
	case nextForeign && nextPart.kind == "caption" && last > first && e.interruptedAt(owner, first) && e.lastBlocks[part] != nil:
		return e.splitRuleRun(owner, first, last, page, sizes, part, nextPart)
	default:
		return false, nil
	}
}

func isFloatOrCaption(part partition) bool { return part.kind == "float" || part.kind == "caption" }

func (e *Evidence) ruleSizes(owner *FlowCandidate, first, last int64) [][]any {
	sizes := make([][]any, 0, last-first+1)
	for slot := first; slot <= last; slot++ {
		item := owner.Items[slot-1]
		e.activeTable, e.activeSlot = item.Table, slot
		size := e.ruleSize(item, owner)
		if size == nil {
			return nil
		}
		sizes = append(sizes, size)
	}
	return sizes
}

func (e *Evidence) progressAt(owner *FlowCandidate, first int64) bool {
	previous, ok := e.ownerProgress.Get(owner.Owner)
	if !ok || previous == int64(len(owner.Items)) {
		return first == 1 || e.neverShipped(owner, 1, first-1)
	}
	return first == previous+1 || e.neverShipped(owner, previous+1, first-1)
}

func (e *Evidence) findRuleOccurrence(ownerID any, first, last int64, page any) int {
	pageNum, hasPage := page.(int64)
	for i, occ := range e.input.FlowOccurrences {
		if !equalValues(occ.Owner, ownerID) || occ.First != first || occ.Last != last || !equalValues(occ.Page, page) {
			continue
		}
		if hasPage && e.slotBlocks != nil {
			if _, seen := e.slotBlocks[SlotKey{asInt(ownerID), first, pageNum}]; seen {
				continue
			}
		}
		return i
	}
	return -1
}

func (e *Evidence) neighborPartition(index int, page any) (partition, bool) {
	if index < 0 || index >= len(e.input.FlowOccurrences) || !equalValues(e.input.FlowOccurrences[index].Page, page) {
		return partition{}, false
	}
	owner, ok := e.owners.Get(e.input.FlowOccurrences[index].Owner)
	if !ok {
		return partition{}, false
	}
	return e.readingPartition(owner), true
}

func (e *Evidence) ownerReturnsAfter(ownerID any, startIdx int, target partition) bool {
	page := e.input.FlowOccurrences[startIdx].Page
	for j := startIdx + 2; j < len(e.input.FlowOccurrences); j++ {
		occ := e.input.FlowOccurrences[j]
		if !equalValues(occ.Page, page) {
			return false
		}
		if !equalValues(occ.Owner, ownerID) {
			continue
		}
		if prev, ok := e.neighborPartition(j-1, page); ok && prev == target {
			return true
		}
	}
	return false
}

func (e *Evidence) floatScopeReady(owner *FlowCandidate, entity any) bool {
	if e.scopes == nil {
		return false
	}
	scope, ok := e.scopes.scopes[entity]
	return ok && scope.Code == "float_context" && less(scope.Seq, owner.Seq)
}

func (e *Evidence) advanceRuleOwner(owner *FlowCandidate, last int64) {
	if previous, ok := e.ownerProgress.Get(owner.Owner); ok && previous == int64(len(owner.Items)) {
		e.ownerUses[owner.Owner]++
	}
	e.ownerProgress.Set(owner.Owner, last)
}

func (e *Evidence) splitRuleRun(owner *FlowCandidate, first, last int64, page any, sizes [][]any, prevPart, nextPart partition) (bool, error) {
	if err := e.recordRuleSlots(owner, first, sizes[:1], page, e.lastBlocks[prevPart]); err != nil {
		return false, err
	}
	e.advanceRuleOwner(owner, last)
	err := e.emitRuleBlock(owner, first+1, sizes[1:], page, nextPart)
	return err == nil, err
}

func (e *Evidence) emitRuleBlock(owner *FlowCandidate, first int64, sizes [][]any, page any, target partition) error {
	if !slices.ContainsFunc(sizes, paints) {
		return nil
	}
	rehomed, key := *owner, e.readingPartition(owner)
	if target.kind == "float" && e.floatScopeReady(owner, target.id) {
		rehomed.Entity, key = target.id, target
	}
	block := e.newBlock("paragraph", &rehomed, page)
	e.lastKeys[key] = blockKey{owner.Owner, e.ownerUses[owner.Owner]}
	return e.recordRuleSlots(owner, first, sizes, page, block)
}

func (e *Evidence) recordRuleSlots(owner *FlowCandidate, first int64, sizes [][]any, page any, block *Block) error {
	for index, size := range sizes {
		e.activeSlot = first + int64(index)
		if err := e.appendRule(block, owner.Items[int(e.activeSlot)-1], size); err != nil {
			return err
		}
		e.recordRuleSlot(owner, page, block)
	}
	return nil
}

func (e *Evidence) recordRuleSlot(owner *FlowCandidate, page any, block *Block) {
	number, ok := page.(int64)
	if block == nil || !ok {
		return
	}
	if e.slotBlocks == nil {
		e.slotBlocks = map[SlotKey]*Block{}
	}
	key := SlotKey{asInt(owner.Owner), e.activeSlot, number}
	if _, seen := e.slotBlocks[key]; !seen {
		e.slotBlocks[key] = block
	}
}
