package theorems

import "github.com/sarielhp/relatex/internal/typstsource/core"

// theoremState is the theorems construct's own state, installed as ctx.Theorems: the head skips (kept across
// passes), the kinds defined and their numbering (each pass), the counter registers and the proof parts (once).
type theoremState struct {
	// headSkips: characters of a paragraph's text a theorem's head takes (the head opens a list's first item).
	headSkips     map[string]int
	theoremKinds  []*helper
	kindNumbering map[string]string
	// switchedInside: the kinds whose numbers change their form inside a list or another block. The definitions of one block stand all
	// before it, where the last one holds, so each theorem in a block has its number with it. Learnt in the first pass, used in the next.
	switchedInside  map[string]bool
	counterRegister map[string]string
	registersReady  bool
	// proofParts: the last part of each proof a heading interrupted, by its first part (lastProofPart).
	proofParts map[string]string
	// titleBars: the images of the title bars left out (TitleBars).
	titleBars map[string]bool
}

// HeadSkip is the characters of the paragraph's text a theorem's head takes.
func (s *theoremState) HeadSkip(id string) int { return s.headSkips[id] }

// theoremsOf is the construct's state, installed on first use.
func theoremsOf(ctx *core.Ctx) *theoremState {
	state, ok := ctx.Theorems.(*theoremState)
	if !ok {
		state = &theoremState{switchedInside: map[string]bool{}}
		ctx.Theorems = state
	}
	return state
}

// Install puts the unit's state on the Ctx (the writer does it when it starts).
func Install(ctx *core.Ctx) { theoremsOf(ctx) }

// BeginPass starts a pass: no kind defined, no numbering chosen.
func (s *theoremState) BeginPass(*core.Ctx) {
	s.theoremKinds = nil
	s.kindNumbering = map[string]string{}
}

// ResetUnitTheorems starts a unit: no kind defined or used.
func ResetUnitTheorems(ctx *core.Ctx) {
	for _, existing := range theoremsOf(ctx).theoremKinds {
		existing.defined = false
		existing.used = false
	}
}
