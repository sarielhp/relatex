package reading

// interruptBesideCaption: a caption set in the text, outside any float (algorithm2e's \caption of an
// algorithm[H], a ruled style painting it between the top rule and the body), reads in a partition of
// its own. Where TeX paints it inside a paragraph of the partition read before it, that paragraph's
// next fragment starts a new block after the caption, the order the page shows (case
// 20261124-algorithm2e-caption-order: "Algorithm 1: y" was read after the body it heads). The
// caption becomes that partition's last read owner; its block stays the partition's last block, so
// a fragment of rules alone still paints into it.
func (e *Evidence) interruptBesideCaption(owner *FlowCandidate) {
	part := e.readingPartition(owner)
	previous, read := e.readPartition, e.readAny
	e.readPartition, e.readAny = part, true
	if !read || part.kind != "caption" || previous == part {
		return
	}
	if _, open := e.lastKeys[previous]; open {
		id := owner.Owner
		e.lastKeys[previous] = blockKey{id, e.ownerUses[id]}
	}
}
