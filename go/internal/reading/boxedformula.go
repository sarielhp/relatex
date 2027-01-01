package reading

// TeX ships a minipage in a line of the paragraph around it, and a displayed formula in the minipage goes with that line: the words beside it
// are lines of their own. Read as the line's, the formula of an item in the minipage would stand behind the list, and the items after it in no
// list (books/0008). It is read where it was set.

// setIn is the owner of a displayed formula at the active slot: the line that ships it, in the place the formula was set in when that is an
// item, a theorem or another part of the document inside the line's own.
func (e *Evidence) setIn(formula any, owner *FlowCandidate) *FlowCandidate {
	if homed := e.homed(owner); homed != owner {
		return homed
	}
	definition, _ := e.formulas.Get(formula)
	if definition == nil || definition.Entity == nil || equalValues(definition.Entity, owner.Entity) {
		return owner
	}
	outer, inner := e.partOf(owner.Entity), e.partOf(definition.Entity)
	if equalValues(outer, inner) || !e.partWithin(inner, outer) {
		return owner
	}
	moved := *owner
	moved.Entity = definition.Entity
	return &moved
}

// partOf is the part of the document an entity stands in: the nearest one that is no paragraph.
func (e *Evidence) partOf(entity any) any {
	for depth := 0; depth < 64 && e.input.paragraph(entity); depth++ {
		entity = e.parents[entity]
	}
	return entity
}

// paragraph is whether an entity is the context of a paragraph.
func (in *StreamInput) paragraph(entity any) bool {
	if in.paragraphs == nil {
		in.paragraphs = map[any]bool{}
		for _, context := range in.Contexts {
			if context.Role == "paragraph" {
				in.paragraphs[context.Entity] = true
			}
		}
	}
	return in.paragraphs[entity]
}

// partWithin is whether one part of the document lies in another.
func (e *Evidence) partWithin(inner, outer any) bool {
	for range 64 {
		parent, known := e.parents[inner]
		if !known {
			return false
		}
		if equalValues(parent, outer) {
			return true
		}
		inner = parent
	}
	return false
}
