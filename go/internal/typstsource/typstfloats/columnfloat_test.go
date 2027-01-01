package typstfloats

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// columnFloatFunction is the preamble's ltd-float.
func columnFloatFunction(t *testing.T) string {
	t.Helper()
	preamble, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "lib", "relatex", "typst_source_preamble.typ"))
	if err != nil {
		t.Fatal(err)
	}
	function := regexp.MustCompile(`(?ms)^#let ltd-float.*?^\}\n`).FindString(string(preamble))
	if function == "" {
		t.Fatal("the preamble has no ltd-float")
	}
	return function
}

func columnFloatPage(columns int) *core.Ctx {
	page := pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 54, Columns: columns, Gutter: 12, TextSize: 10, Pitch: 12}
	return floatDefectContext(page, map[string]*paperdoc.Node{}, "f")
}

func TestSplitPlacement(t *testing.T) {
	node := &paperdoc.Node{ID: "f", Type: "figure_float"}
	wide := `, placement: top, scope: "parent"`
	cases := []struct {
		name            string
		columns         int
		options         string
		own             bool
		figure, placing string
	}{
		{"column float", 2, inFlow, true, "", "684pt, placement: none"},
		{"low float across the columns", 2, wide, true, wide, ""},
		{"float in the title", 2, inFlow, false, inFlow, ""},
		{"one column", 1, placedAuto, true, placedAuto, ""},
		{"tall text in one column", 1, inFlow, true, "", "684pt, placement: none"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			figure, placing := splitPlacement(columnFloatPage(test.columns), node, test.options, test.own)
			if figure != test.figure || placing != test.placing {
				t.Errorf("splitPlacement = %q, %q; want %q, %q", figure, placing, test.figure, test.placing)
			}
		})
	}
}

// A float of displays alone has no recorded height but what LaTeX printed: a tall one is checked for its fit.
func TestTallFloatOfDisplays(t *testing.T) {
	float := &paperdoc.Node{ID: "f", Type: "table_float", Children: []string{"d"}}
	placing := func(columns int, options string, bottom float64, pages ...int) string {
		ctx := columnFloatPage(columns)
		ctx.Doc.Nodes["f"], ctx.Doc.Nodes["d"] = float, &paperdoc.Node{ID: "d", Type: "display_math"}
		ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"d": pages}).WithGlyphs(map[string][]pagesetup.Glyph{
			"d": {{Page: 2, X: 100, Y: 60}, {Page: 2, X: 100, Y: bottom}},
		})
		if options == "" {
			options = floatPlacement(ctx, core.Env{}, float, nil)
		}
		_, placed := splitPlacement(ctx, float, options, true)
		return placed
	}
	wide := `, placement: top, scope: "parent"`
	if got := placing(2, wide, 700, 2); got != "684pt"+wide {
		t.Errorf("tall across the columns: %q", got)
	}
	if got := placing(2, wide, 200, 2); got != "" {
		t.Errorf("low across the columns: %q", got)
	}
	if got := placing(1, "", 700, 2); got != "684pt, placement: none" {
		t.Errorf("tall in one column: %q", got)
	}
	if got := placing(1, "", 200, 2); got != "" {
		t.Errorf("low in one column: %q", got)
	}
	if got := placing(1, "", 700, 2, 3); got != "" {
		t.Errorf("one LaTeX broke over pages: %q", got)
	}
}

func TestAfterBlock(t *testing.T) {
	ctx := columnFloatPage(2)
	inItem := func(env core.Env, own bool) string {
		return ctx.Scope.Nested(func() string { return afterBlock(ctx, env, own, "FLOAT") })
	}
	if got := inItem(core.Env{}, false); got != "FLOAT" {
		t.Errorf("a figure of the item moved: %q", got)
	}
	if got := inItem(core.Env{NoteDepth: 1}, true); got != "FLOAT" {
		t.Errorf("a figure of a note moved: %q", got)
	}
	if got := inItem(core.Env{}, true); got != "" {
		t.Errorf("a page float stayed in the item: %q", got)
	}
	if got, ok := Release(ctx); !ok || got != "FLOAT" {
		t.Errorf("Release = %q, %v", got, ok)
	}
	if got := afterBlock(ctx, core.Env{}, true, "FLOAT"); got != "FLOAT" {
		t.Errorf("a float of the text moved: %q", got)
	}
}

// In a document with a float across the columns every column float is one that moves on where it does not fit; one its
// author set here stays in the list item that holds it.
func TestFloatPlacementBesideWideFloat(t *testing.T) {
	ctx := columnFloatPage(2)
	no, here := false, "H"
	node := &paperdoc.Node{ID: "f", Type: "figure_float", Semantics: &paperdoc.Semantics{Starred: &no}}
	fixed := &paperdoc.Node{ID: "h", Type: "figure_float", Semantics: &paperdoc.Semantics{Starred: &no, Placement: &here}}
	ctx.Doc.Nodes["f"], ctx.Doc.Nodes["h"] = node, fixed
	inItem := func(node *paperdoc.Node) string {
		return ctx.Scope.Nested(func() string { return floatPlacement(ctx, core.Env{}, node, nil) })
	}
	if got := floatPlacement(ctx, core.Env{}, node, nil); got != "" {
		t.Errorf("a float in a document without wide ones is placed %q", got)
	}
	*state(ctx).wideFloats = true
	for _, float := range []*paperdoc.Node{node, fixed} {
		if got := floatPlacement(ctx, core.Env{}, float, nil); got != inFlow {
			t.Errorf("float %s beside a wide one is placed %q", float.ID, got)
		}
	}
	state(ctx).placed = []string{"table_float"}
	if got := inItem(node); got != inFlow {
		t.Errorf("a float of an item is placed %q", got)
	}
	if got := inItem(fixed); got != "" {
		t.Errorf("a float set here in an item is placed %q", got)
	}
	state(ctx).placed = []string{"figure_float"}
	if got := floatPlacement(ctx, core.Env{}, node, nil); got != placedAuto {
		t.Errorf("a figure after a placed figure is placed %q", got)
	}
	if got := floatPlacement(ctx, core.Env{}, fixed, nil); got != inFlow {
		t.Errorf("a figure set here after a placed figure is placed %q", got)
	}
	ctx.Floats.BeginPass()
	if got := floatPlacement(ctx, core.Env{}, node, nil); got != inFlow {
		t.Errorf("a figure of the next pass is placed %q", got)
	}
}
