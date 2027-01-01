package reading

import "reflect"

// strayCopy: a paragraph typeset twice (a caption measured, then set) can ship a hyphen or a
// ligature of its first copy inside the second, which lacks those items: the first copy never
// ships its first slot, only such one-item fragments. A line of code whose first word stands behind the code did ship it.
func (e *Evidence) strayCopy(owner *FlowCandidate) bool {
	id, _ := owner.Owner.(int64)
	return owner.Group == "paragraph" && e.neverShipped(owner, 1, 1) && !(e.input != nil && e.input.Behind[SlotKey{Owner: id, Slot: 1}])
}

// fragmentHost is the open block a stray copy's fragment belongs to: the paragraph of the same
// entity still in progress around it, which resumes after the fragment. Nil when there is none.
func (e *Evidence) fragmentHost(owner *FlowCandidate) *Block {
	part := e.readingPartition(owner)
	last, key := e.lastBlocks[part], e.lastKeys[part]
	if last == nil || last.Type == "display_math" || equalValues(key.owner, owner.Owner) ||
		!equalValues(last.Entity, owner.Entity) || !e.strayCopy(owner) {
		return nil
	}
	host, found := e.owners.Get(key.owner)
	progress, _ := e.ownerProgress.Get(key.owner)
	if !found || host.Group != "paragraph" || progress >= int64(len(host.Items)) {
		return nil
	}
	return last
}

// continuesUnboxedTail reports whether owner is the unpacked last line of previousID's
// incomplete paragraph (as amsart's \@makecaption pops \lastbox and re-typesets it with
// \noindent\unhbox\@ne\par), continuing last without a paragraph break.
func (e *Evidence) continuesUnboxedTail(last *Block, previousID any, owner *FlowCandidate) bool {
	if last == nil || last.Type == "display_math" || owner.Group != "paragraph" ||
		opensWithLabel(owner) || owner.leadingLabel != nil {
		return false
	}
	if e.paragraphStarts[ruleKey{owner.Owner, e.activeSlot}] != noLine {
		return false
	}
	previous, ok := e.owners.Get(previousID)
	if !ok || previous.Group != "paragraph" || previous.Role != owner.Role ||
		equalValues(previous.Owner, owner.Owner) || !equalValues(previous.Entity, owner.Entity) {
		return false
	}
	if !equalValues(last.Entity, e.floatOf(e.labelOwner(owner).Entity)) {
		return false
	}
	progress, ok := e.ownerProgress.Get(previous.Owner)
	size := int64(len(previous.Items))
	if !ok || progress <= 0 || progress >= size || !e.neverShipped(previous, progress+1, size) {
		return false
	}
	return sameFlowTail(previous.Items[progress:], owner.Items)
}

func sameFlowTail(tail, items []*FlowItem) bool {
	if len(tail) == 0 || len(tail) != len(items) {
		return false
	}
	for i := range tail {
		if !sameFlowItem(tail[i], items[i]) {
			return false
		}
	}
	return true
}

func sameFlowItem(a, b *FlowItem) bool {
	if a == nil || b == nil {
		return false
	}
	if a.Type != b.Type || a.Text != b.Text || a.Space != b.Space ||
		a.Decoration != b.Decoration || a.Script != b.Script ||
		!sameCitation(a.Citation, b.Citation) || !reflect.DeepEqual(a.Image, b.Image) {
		return false
	}
	for _, pair := range [][2]any{
		{a.Style, b.Style}, {a.Formula, b.Formula}, {a.Fragment, b.Fragment}, {a.Position, b.Position},
		{a.Reference, b.Reference}, {a.NoteMark, b.NoteMark}, {a.NoteNumber, b.NoteNumber},
		{a.ExternalLinkRaw, b.ExternalLinkRaw}, {a.Symbol, b.Symbol}, {a.Graphic, b.Graphic},
	} {
		if !equalValues(pair[0], pair[1]) {
			return false
		}
	}
	return true
}
