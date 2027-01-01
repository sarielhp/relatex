package blocks

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// printBreakCtx is a three-row align recorded as one display per row (papers/0060), with the
// print PDF's pages of each node given.
func printBreakCtx(printed map[string][]int) (*core.Ctx, *paperdoc.Node) {
	entity := int64(9)
	environment := "align"
	nodes := map[string]*paperdoc.Node{"root": {ID: "root", Type: "section", Children: []string{"d1", "d2", "d3"}}}
	parents := map[string]string{}
	for _, name := range []string{"1", "2", "3"} {
		tag := "(" + name + ")"
		mathml := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>` + tag + `</mtext></mtd><mtd><mi>a</mi></mtd><mtd><mrow><mo>=</mo><mi>b</mi></mrow></mtd></mtr></mtable></math>`
		mathID, rowID, displayID := "m"+name, "r"+name, "d"+name
		nodes[mathID] = &paperdoc.Node{ID: mathID, Type: "math", MathML: &mathml, Children: []string{rowID}}
		nodes[rowID] = &paperdoc.Node{ID: rowID, Type: "math_row", Tag: &tag, HasTag: true}
		nodes[displayID] = &paperdoc.Node{ID: displayID, Type: "display_math", Semantics: &paperdoc.Semantics{Entity: &entity, Environment: &environment},
			Content: []*paperdoc.Span{{Type: "math", Node: &mathID}}}
		parents[displayID] = "root"
	}
	ctx := core.New(core.DocFacts{Nodes: nodes}, &blockTestHost{})
	ctx.Page.Printed = pagesetup.NewPrintedPages(printed)
	ctx.Parents = core.NewParents(parents)
	return ctx, nodes["d1"]
}

const breakableDisplay = "#[#show math.equation: set block(breakable: true)\n#block(width: 100%, spacing: ltd-room)[#ltd-aligned-tags("

// A merged alignment LaTeX broke across pages (its rows' formulas printed on two pages, case
// 20261216-tall-display) breaks between its rows in Typst too; one LaTeX set whole on one page
// (even a page after the text before it) and every one of a build without glyph owners stay one
// unbreakable block; a display in a float or a note never breaks.
func TestMergedDisplayBreaksOnlyWhereLaTeXBrokeIt(t *testing.T) {
	cases := []struct {
		name      string
		printed   map[string][]int
		env       core.Env
		breakable bool
	}{
		{"broken after its first row", map[string][]int{"m1": {3}, "m2": {4}, "m3": {4}, "p": {3}}, core.Env{}, true},
		{"broken before its last row", map[string][]int{"m1": {3}, "m2": {3}, "m3": {4}}, core.Env{}, true},
		{"broken inside a theorem", map[string][]int{"m1": {3}, "m2": {4}, "m3": {4}}, core.Env{TheoremDepth: 1}, true},
		{"set whole on one page", map[string][]int{"m1": {3}, "m2": {3}, "m3": {3}, "p": {2, 3}}, core.Env{}, false},
		{"set whole on the next page", map[string][]int{"m1": {4}, "m2": {4}, "m3": {4}, "p": {3}}, core.Env{}, false},
		{"no glyph owners", nil, core.Env{}, false},
		{"broken in a float", map[string][]int{"m1": {3}, "m2": {4}, "m3": {4}}, core.Env{FloatDepth: 1}, false},
		{"broken in a table", map[string][]int{"m1": {3}, "m2": {4}, "m3": {4}}, core.Env{TableDepth: 1}, false},
		{"broken in a note", map[string][]int{"m1": {3}, "m2": {4}, "m3": {4}}, core.Env{NoteDepth: 1}, false},
	}
	for _, test := range cases {
		ctx, first := printBreakCtx(test.printed)
		// The lead-in (StickyLeadIn) and the proof around it (displayRowsTall) read the same answer.
		if ctx.DisplayBreaks(test.env, first) != test.breakable {
			t.Errorf("%s: DisplayBreaks = %v, want %v", test.name, !test.breakable, test.breakable)
		}
		got := Display(ctx, test.env, first)
		if strings.HasPrefix(got, breakableDisplay) != test.breakable {
			t.Errorf("%s: display = %q, breakable want %v", test.name, got, test.breakable)
		}
		if !test.breakable && !strings.HasPrefix(got, "#block(breakable: false, width: 100%, spacing: ltd-room)[#ltd-aligned-tags(") {
			t.Errorf("%s: a display LaTeX kept together is not kept together: %q", test.name, got)
		}
		if test.breakable && (!strings.HasSuffix(strings.SplitN(got, "\n#metadata", 2)[0], "<ltd-aligned>])]]") || strings.Contains(got, "breakable: false")) {
			t.Errorf("%s: the breakable display is not the merged display, whole: %q", test.name, got)
		}
	}
}
