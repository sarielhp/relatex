// Package floats is the floats area: float membership read from the print tree, plugged into the kernel's passes
// through the area registry (areas.Floats, wired in go/internal/pipeline/areas.go).
package floats

import (
	"slices"

	"github.com/sarielhp/relatex/internal/printtree"
)

// Float membership read from the print tree (decision 200, plan step E2 "floats and captions"), not inferred from the
// collector's float_member records, the context ancestry or a window of record sequence numbers.
//
// Every key is a collector context id: a float, caption, display, list, item, theorem, proof, note or listing entity
// carries its context in info.context, and every context record carries the box entity in force when it opened
// (box_entity). Membership is the nearest partition on the box chain: a float holds what TeX set in it, but a caption
// is its own reading partition and a note's body prints at the page foot, so a walk stops at the nearest float,
// caption or note (a footnote set in a caption is the note's, case 20261124-cov2-caption-footnote-short).

// maxChain bounds a box chain walk (the collector's own limit on nested contexts is 64).
const maxChain = 256

// partitionTypes end a membership walk.
var partitionTypes = map[string]bool{"float": true, "caption": true, "note": true}

// memberTypes are the structures the collector enters as contexts of their own (relatex.lua tree_kinds): one set
// directly in a float's body joins the float whole.
var memberTypes = map[string]bool{"list": true, "item": true, "theorem": true, "proof": true, "note": true, "listing": true}

// Floats answers which float a context, a box entity or a flow owner was set in.
type Floats struct {
	entities   map[int64]*printtree.Entity
	byContext  map[int64]*printtree.Entity // context -> the entity that carries it (the first one opened)
	contextBox map[int64]int64             // context -> the box entity in force when it opened
	members    map[int64]int64             // direct member context -> float context
}

// New reads the float membership of a pass's entities; contextBoxes is each context record's box_entity.
func New(entities []printtree.Entity, contextBoxes map[int64]int64) *Floats {
	f := &Floats{entities: map[int64]*printtree.Entity{}, byContext: map[int64]*printtree.Entity{}, contextBox: contextBoxes,
		members: map[int64]int64{}}
	for i := range entities {
		e := &entities[i]
		f.entities[e.ID] = e
	}
	ids := make([]int64, 0, len(f.entities))
	for id := range f.entities {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		e := f.entities[id]
		context := e.Context()
		if context == 0 {
			continue
		}
		if _, known := f.byContext[context]; !known {
			f.byContext[context] = e
		}
	}
	f.bindMembers()
	return f
}

// Treed reports whether the build wrote a print tree (a build without the tree file has no entities).
func (f *Floats) Treed() bool { return len(f.entities) > 0 }

// IsFloat reports whether the context is a float environment's own.
func (f *Floats) IsFloat(context int64) bool {
	e := f.byContext[context]
	return e != nil && e.Type == "float"
}

// partition is the nearest float, caption or note on the box chain from box up (nil: none).
func (f *Floats) partition(box int64) *printtree.Entity {
	for depth := 0; box > 0 && depth < maxChain; depth++ {
		e := f.entities[box]
		if e == nil {
			return nil
		}
		if partitionTypes[e.Type] {
			return e
		}
		box = e.Parent
	}
	return nil
}

// FloatOfBox is the context of the float box was set in, box itself included (0: its nearest partition is a caption,
// a note or none).
func (f *Floats) FloatOfBox(box int64) int64 {
	if p := f.partition(box); p != nil && p.Type == "float" {
		return p.Context()
	}
	return 0
}

// outerBox is the box in force when a context opened: its entity's parent box, else the context record's box_entity.
func (f *Floats) outerBox(context int64) (int64, bool) {
	if e := f.byContext[context]; e != nil {
		return e.Parent, true
	}
	box, ok := f.contextBox[context]
	return box, ok
}

// FloatOf is the float a context was set in, itself left out (0: none), and whether the tree places the context.
func (f *Floats) FloatOf(context int64) (int64, bool) {
	box, ok := f.outerBox(context)
	if !ok {
		return 0, false
	}
	return f.FloatOfBox(box), true
}

// DisplayFloat is the float a display environment's context was set in (0: none), and whether the tree knows it.
func (f *Floats) DisplayFloat(context int64) (int64, bool) {
	e := f.byContext[context]
	if e == nil || e.Type != "display" {
		return 0, false
	}
	return f.FloatOfBox(e.Parent), true
}

// MemberFloat is the float a structure context (list, item, theorem, proof, note, listing) set directly in a float's
// body joins (0, false: it is no direct member).
func (f *Floats) MemberFloat(context int64) (int64, bool) {
	float, ok := f.members[context]
	return float, ok
}

// Members are the float's direct members' contexts, ascending.
func (f *Floats) Members(float int64) []int64 {
	var result []int64
	for context, owner := range f.members {
		if owner == float {
			result = append(result, context)
		}
	}
	slices.Sort(result)
	return result
}

// bindMembers finds the structures set in a float's body that no other structure of the same float holds.
func (f *Floats) bindMembers() {
	inside := map[int64]int64{} // structure entity id -> float context
	for id, e := range f.entities {
		if !memberTypes[e.Type] || e.Context() == 0 {
			continue
		}
		if float := f.FloatOfBox(e.Parent); float != 0 {
			inside[id] = float
		}
	}
	for id, float := range inside {
		if !f.heldByStructure(f.entities[id], float, inside) {
			f.members[f.entities[id].Context()] = float
		}
	}
}

// heldByStructure: another structure of the same float holds e, by its scope chain (an item in a list) or its box
// chain below the float (a theorem in a note set in the float).
func (f *Floats) heldByStructure(e *printtree.Entity, float int64, inside map[int64]int64) bool {
	seen := map[int64]bool{e.ID: true}
	for id, depth := e.ScopeParent, 0; id != 0 && !seen[id] && depth < maxChain; depth++ {
		seen[id] = true
		if inside[id] == float {
			return true
		}
		parent := f.entities[id]
		if parent == nil {
			break
		}
		id = parent.ScopeParent
	}
	for id, depth := e.Parent, 0; id != 0 && !seen[id] && depth < maxChain; depth++ {
		seen[id] = true
		parent := f.entities[id]
		if parent == nil || parent.Type == "float" {
			break
		}
		if inside[id] == float {
			return true
		}
		id = parent.Parent
	}
	return false
}
