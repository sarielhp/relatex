package reading

// strayCopy: a paragraph typeset twice (a caption measured, then set) can ship a hyphen or a
// ligature of its first copy inside the second, which lacks those items: the first copy never
// ships its first slot, only such one-item fragments.
func (e *Evidence) strayCopy(owner *FlowCandidate) bool {
	return owner.Group == "paragraph" && e.neverShipped(owner, 1, 1)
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
