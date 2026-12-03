package notes

import (
	"maps"

	"github.com/sarielhp/relatex/internal/printtree"
)

// Note body membership read from the print tree (decision 200; tex/relatex-tree.lua), not inferred from the context
// ancestry. A footnote body is one box entity of type "note" whose info.context is the body's footnote context (the
// note_body record's entity). The collector stamps every context record and every flow owner with the box entity in
// force when it opened or was captured (box_entity). Content belongs to the note whose entity is the nearest note on
// the box chain of its box entity.

// maxBoxDepth bounds a box chain walk (the collector's own limit on nested contexts is 64).
const maxBoxDepth = 256

// Binding is one note_body record's note and its footnote context.
type Binding struct {
	Note, Context int64
}

// Membership answers which note a box entity or a context belongs to.
type Membership struct {
	boxParent   map[int64]int64 // print-tree box entity -> its box parent (0: none)
	noteOfBox   map[int64]int64 // print-tree note entity -> note id
	contextBox  map[int64]int64 // context -> the box entity in force when it opened
	noteOfFrame map[int64]int64 // footnote context -> note id
}

// NewMembership binds each note to its print-tree note entity. It answers the notes the tree has no entity for (a
// stream without the tree file, or a body the tree did not record): their content cannot be told apart from the main
// text, and the caller declares them.
func NewMembership(entities []printtree.Entity, contextBoxes map[int64]int64, bindings []Binding) (*Membership, []int64) {
	m := &Membership{boxParent: map[int64]int64{}, noteOfBox: map[int64]int64{}, contextBox: maps.Clone(contextBoxes),
		noteOfFrame: map[int64]int64{}}
	noteEntity := map[int64]int64{} // footnote context -> note entity
	for _, entity := range entities {
		if entity.Class == printtree.ClassBox {
			m.boxParent[entity.ID] = entity.Parent
		}
		if context, ok := treeContext(entity); ok && entity.Type == "note" {
			noteEntity[context] = entity.ID
		}
	}
	var untreed []int64
	for _, binding := range bindings {
		entity, ok := noteEntity[binding.Context]
		if !ok {
			untreed = append(untreed, binding.Note)
			continue
		}
		m.noteOfBox[entity] = binding.Note
		m.noteOfFrame[binding.Context] = binding.Note
	}
	return m, untreed
}

// NoteOfBox is the note whose entity is box or its nearest note ancestor on the box chain.
func (m *Membership) NoteOfBox(box int64) (int64, bool) {
	for depth := 0; box > 0 && depth < maxBoxDepth; depth++ {
		if note, ok := m.noteOfBox[box]; ok {
			return note, true
		}
		box = m.boxParent[box]
	}
	return 0, false
}

// NoteOfContext is the note a context belongs to: a footnote context is its own note's (it opens just before its note
// entity); any other context belongs where the box entity in force when it opened does.
func (m *Membership) NoteOfContext(context int64) (int64, bool) {
	if note, ok := m.noteOfFrame[context]; ok {
		return note, true
	}
	return m.NoteOfBox(m.contextBox[context])
}
