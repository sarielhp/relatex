package paperdoc

func (b *builder) buildNote(note *noteIn) {
	b.buildStructure(note.structure, note.id, &note.entity)
	for _, block := range note.blocks {
		b.buildBlock(block)
	}
	labels := []NoteLabel{}
	for _, label := range note.labels {
		built := NoteLabel{Text: label.text, Block: b.uid("block", label.block)}
		if label.hasStyle || label.style != nil {
			validateStyleTyped(label.style)
			built.Style = label.style.clone()
		}
		if label.occurrence != nil {
			math := b.uid("math", *label.occurrence)
			built.Math = &math
			owner := b.node(built.Block)
			owner.Children = append([]string{math}, owner.Children...)
		}
		labels = append(labels, built)
	}
	callsites := []Callsite{}
	for _, callsite := range note.callsites {
		callsites = append(callsites, Callsite{ID: b.uid("callsite", callsite.ID), Block: b.uid("block", callsite.Block)})
	}
	node, ok := b.nodes[b.uid("note", note.id)]
	if !ok {
		lookupFail("key not found: note")
	}
	node.Number, node.SourceParent, node.Labels, node.Callsites, node.HasNote = new(note.number), new(note.parent), labels, callsites, true
	kind := note.noteKind
	if !kind.Valid() {
		kind = InferNoteKind(note.number, note.isTitleNote)
	}
	if node.Semantics == nil {
		node.Semantics = &Semantics{Kind: new("note"), NoteKind: kind}
	} else {
		node.Semantics.NoteKind = kind
	}
}
