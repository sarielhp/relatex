package typstfloats

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// floatsState is the floats unit's state, installed on ctx.Floats (decision 204): its answers to others, and the
// memo of its two parent-scope answers for the last key (in and anchor) asked: whether a float there sets full
// width, and the blocks around it. Nothing resets the memo; the key decides.
type floatsState struct {
	ctx           *core.Ctx
	floated       *bool
	floatedIn     string
	neighbours    []*paperdoc.Node
	neighboursIn  string
	neighboursSet bool
}

// Install puts the unit's state on the Ctx (the writer does it when it starts).
func Install(ctx *core.Ctx) { ctx.Floats = &floatsState{ctx: ctx} }

// state is the unit's state, installed on first use.
func state(ctx *core.Ctx) *floatsState {
	s, ok := ctx.Floats.(*floatsState)
	if !ok {
		s = &floatsState{ctx: ctx}
		ctx.Floats = s
	}
	return s
}

func (s *floatsState) WideFloatOptions(node *paperdoc.Node) string {
	return WideFloatOptions(s.ctx, node)
}

func (s *floatsState) ParentFloatedIn(in, anchor string, env core.Env) bool {
	return ParentFloatedIn(s.ctx, env, in, anchor)
}

func (s *floatsState) WholeTableReserveFor(anchor string, env core.Env) float64 {
	return WholeTableReserveFor(s.ctx, env, anchor)
}
