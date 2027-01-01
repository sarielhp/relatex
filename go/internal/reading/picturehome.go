package reading

// A picture TeX draws in a float (a TikZ picture in a figure) is set in the float's paragraph; the box that ships
// it can be packed later, when the page is output (an adjusted_hbox), and the collector records that box's owner in
// the context current then: the body paragraph under way, not the float (papers3/0593: Figure 2's picture, graphic
// 5, set in the float's entity 33, ships in an adjusted_hbox of the body paragraph 39). Read there, the picture
// becomes a paragraph of the section beside its float, which then holds only its caption. The picture is read in
// the float it was set in.

// pictureHomes are, by graphic id, the entity of the paragraph TeX set each picture in, when that paragraph is in
// a float and is the only one holding the picture's items. Built once.
func (e *Evidence) pictureHomes() map[string]int64 {
	if e.homes != nil {
		return e.homes
	}
	found := map[string]int64{}
	shared := map[string]bool{}
	for _, record := range e.input.FlowCandidates {
		if record.Group == "adjusted_hbox" {
			continue
		}
		for _, item := range record.Items {
			if item == nil || item.Type != "graphic" {
				continue
			}
			graphic, entity := toS(item.Graphic), e.floatOf(record.Entity)
			// The box that ships the picture is set in whatever context is current, outside the float.
			if !e.inFloat(entity) {
				continue
			}
			if previous, seen := found[graphic]; seen && !equalValues(previous, entity) {
				shared[graphic] = true
			}
			found[graphic] = asInt(entity)
		}
	}
	e.homes = map[string]int64{}
	for graphic, entity := range found {
		if !shared[graphic] {
			e.homes[graphic] = entity
		}
	}
	return e.homes
}

// inFloat: the entity is a float's or a caption's, or descends from one.
func (e *Evidence) inFloat(entity any) bool {
	for depth := 0; depth < 64 && entity != nil; depth++ {
		if e.floats[entity] {
			return true
		}
		parent, ok := e.parents[entity]
		if !ok {
			return false
		}
		entity = parent
	}
	return false
}

// rehomedPicture reads a picture's graphic item in the float it was set in when the box shipping it is an
// adjusted_hbox recorded in another context, or in the task it was set in (homed); true when it did (the item needs no other reading).
func (e *Evidence) rehomedPicture(item *FlowItem, owner *FlowCandidate, page any) (bool, error) {
	if item.Type != "graphic" {
		return false, nil
	}
	rehomed := e.homed(owner)
	if home, ok := e.pictureHomes()[toS(item.Graphic)]; ok && owner.Group == "adjusted_hbox" && !equalValues(home, owner.Entity) {
		moved := *owner
		moved.Entity = home
		rehomed = &moved
	}
	if rehomed == owner {
		return false, nil
	}
	if e.media == nil {
		return true, nil
	}
	pending, err := e.media.renderedPending(item, page)
	if err != nil || !pending {
		return true, err
	}
	block := e.newBlock("paragraph", rehomed, page)
	return true, e.appendRendered(block, item, page)
}

// recordFloatContext notes a float or caption context (inFloat), and that of a display set in a float (a circuit in \[…\], papers6/0004).
func (e *Evidence) recordFloatContext(row *DiagnosticRecord) {
	if row.Code == "float_context" || row.Code == "caption_context" || row.Code == "equation_context" && positiveNumber(row.Float) {
		e.floats[row.Entity] = true
	}
}
