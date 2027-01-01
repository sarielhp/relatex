package core

import "github.com/sarielhp/relatex/internal/paperdoc"

// Floats is the floats unit's answers others read (decision 204): a float's placement options when it spans both
// columns, whether a table in the float in ("" at the top level, in the block anchor) stands among floats spanning
// both columns, and the caption space such a table leaves. The unit installs its own type when the writer starts;
// until then no float spans the columns.
type Floats interface {
	BeginPass()
	WideFloatOptions(node *paperdoc.Node) string
	ParentFloatedIn(in, anchor string, env Env) bool
	WholeTableReserveFor(anchor string, env Env) float64
}

type noFloats struct{}

func (noFloats) BeginPass()                               {}
func (noFloats) WideFloatOptions(*paperdoc.Node) string   { return "" }
func (noFloats) ParentFloatedIn(string, string, Env) bool { return false }
func (noFloats) WholeTableReserveFor(string, Env) float64 { return 0 }
