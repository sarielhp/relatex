package reading

import "strings"

// staleSubcaptionLabel: subcaption writes sub@X for any \label TeX runs inside a subfigure, with the
// subfigure letter of the moment. A \label run there before the subfigure's caption by another package
// (acronym's first \acs{NLP} in subfigure (b)'s drawing, papers4/1538) records the previous subfigure's
// letter ("a"), the counter and anchor of that package's own \phantomsection (section, section*.14) and
// the enclosing heading as its target. The letter prints only at the subfigure caption that set it, the
// object a stale number names (decision 196's stale numbers): the label is read as that caption's, the
// latest sub@ label of a subfigure counter in the same float before it with the same number, keeping its
// own name, number and anchor. Any other label is returned as is.
func (e *Evidence) staleSubcaptionLabel(label *LabelRecord) *LabelRecord {
	name, number := toS(label.Name), label.Number
	if !strings.HasPrefix(name, "sub@") || number == "" || strings.HasPrefix(label.Counter, "sub") ||
		!e.floatEntity(label.Entity) {
		return label
	}
	var caption *LabelRecord
	for _, row := range e.input.Labels {
		if !less(row.Seq, label.Seq) {
			break
		}
		if strings.HasPrefix(toS(row.Name), "sub@") && strings.HasPrefix(row.Counter, "sub") &&
			equalValues(row.Entity, label.Entity) {
			caption = row
		}
	}
	if caption == nil || caption.Number != number || !positive(caption.TargetEntity) {
		return label
	}
	cp := *label
	cp.Counter = caption.Counter
	cp.TargetEntity = caption.TargetEntity
	cp.Title = caption.Title
	cp.HasTitle = true
	return &cp
}

// floatEntity: some caption context of the stream names the entity as its float.
func (e *Evidence) floatEntity(entity any) bool {
	if !positive(entity) {
		return false
	}
	for _, row := range e.input.Diagnostics {
		if row.Code == "caption_context" && equalValues(row.Float, entity) {
			return true
		}
	}
	return false
}
