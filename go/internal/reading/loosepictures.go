package reading

import "slices"

// A PiCTeX picture set in vertical mode (a \triangle between paragraphs) is a box no flow occurrence reads: it
// ships no text of its own, and only its context's diagnostic says it is on a page. Each is read as a paragraph
// of its own, before the first block whose flow TeX built after the box.

// readLoosePictures reads the PiCTeX pictures no occurrence placed.
func (e *Evidence) readLoosePictures() error {
	if e.media == nil {
		return nil
	}
	for _, diagnostic := range e.diagnostics {
		if diagnostic.feature != "pictex" {
			continue
		}
		if err := e.readLoosePicture(diagnostic.context, diagnostic.Raw["page"]); err != nil {
			return err
		}
	}
	return nil
}

func (e *Evidence) readLoosePicture(context, page any) error {
	owner, item := e.looseBox(context)
	if owner == nil {
		return nil
	}
	pending, err := e.media.renderedPending(item, page)
	if err != nil || !pending {
		return err
	}
	read := len(e.blocks)
	block := e.newBlock("paragraph", owner, page)
	if err := e.appendRendered(block, item, page); err != nil {
		return err
	}
	e.blocks = slices.Insert(e.blocks[:read], e.looseIndex(e.blocks[:read], block, owner.Seq), block)
	return nil
}

// looseBox is the box of its own, none of whose items a page ships as flow, that holds the picture's item.
func (e *Evidence) looseBox(context any) (*FlowCandidate, *FlowItem) {
	for _, record := range e.input.FlowCandidates {
		if record.Group != "hbox" || !e.neverShipped(record, 1, int64(len(record.Items))) {
			continue
		}
		for _, item := range record.Items {
			if item != nil && item.Type == "graphic" && equalValues(item.Graphic, context) {
				return record, item
			}
		}
	}
	return nil, nil
}

// looseIndex is where the picture's block goes among the blocks read: before the first of its own context or of
// one inside it (a float's caption) whose flow TeX built after the box, else after that context's last, so that a float's blocks
// stay together; a context with no other block is placed by the order TeX built the flows.
func (e *Evidence) looseIndex(blocks []*Block, picture *Block, seq any) int {
	later := func(block *Block) bool { return e.builtLater(block, seq) }
	captions := e.captionsOf(picture.Entity)
	same := func(block *Block) bool {
		return e.isEntityAncestor(picture.Entity, block.Entity) || captions[toS(block.Entity)]
	}
	if index := slices.IndexFunc(blocks, func(block *Block) bool { return same(block) && later(block) }); index >= 0 {
		return index
	}
	for index, block := range slices.Backward(blocks) {
		if same(block) {
			return index + 1
		}
	}
	if index := slices.IndexFunc(blocks, later); index >= 0 {
		return index
	}
	return len(blocks)
}

// captionsOf are the caption contexts of a float, by entity.
func (e *Evidence) captionsOf(float any) map[string]bool {
	captions := map[string]bool{}
	for _, row := range e.input.Diagnostics {
		if row.Code == "caption_context" && row.HasFloat && equalValues(row.Float, float) {
			captions[toS(row.Entity)] = true
		}
	}
	return captions
}

// builtLater: TeX built the block's flow after the record numbered seq.
func (e *Evidence) builtLater(block *Block, seq any) bool {
	owner, found := e.owners.Get(block.Owner)
	if !found {
		return false
	}
	later, err := orderedNumbers(seq, owner.Seq)
	return err == nil && later
}
