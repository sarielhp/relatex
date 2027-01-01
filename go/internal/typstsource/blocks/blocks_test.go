package blocks

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/theorems"
)

type blockTestHost struct {
	core.Renderer
	page pagesetup.PageSetup
}

// Consecutive per-row align displays (papers/0060, papers2/0252) and one display
// whose rows are each numbered print as one display, its tags as final cells.
func TestMergedAlignmentDisplay(t *testing.T) {
	entity := int64(7)
	env := "align"
	row := func(id, tag string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "math_row", Tag: &tag, HasTag: true}
	}
	math := func(id, tag, left, right string) *paperdoc.Node {
		mathml := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>` + tag + `</mtext></mtd><mtd><mi>` + left + `</mi></mtd><mtd><mrow><mo>=</mo><mi>` + right + `</mi></mrow></mtd></mtr></mtable></math>`
		return &paperdoc.Node{ID: id, Type: "math", MathML: &mathml}
	}
	display := func(id, mathID string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "display_math", Semantics: &paperdoc.Semantics{Entity: &entity, Environment: &env},
			Content: []*paperdoc.Span{{Type: "math", Node: &mathID}}}
	}
	d1, d2 := display("d1", "m1"), display("d2", "m2")
	nodes := map[string]*paperdoc.Node{
		"m1": math("m1", "(1)", "x", "y"), "r1": row("r1", "(1)"),
		"m2": math("m2", "(2)", "a", "b"), "r2": row("r2", "(2)"),
		"d1": d1, "d2": d2, "root": {ID: "root", Type: "section", Children: []string{"d1", "d2"}},
	}
	nodes["m1"].Children = []string{"r1"}
	nodes["m2"].Children = []string{"r2"}
	host := &blockTestHost{}
	ctx := core.New(core.DocFacts{Nodes: nodes}, host)
	ctx.Labels = core.NewLabels(core.LabelState{Names: map[string]string{"eq:x": "eq-x", "eq:a": "eq-a"}, ByTarget: map[string][]string{"r1": {"eq:x"}, "r2": {"eq:a"}}, Placed: map[string]string{}, Claimed: map[string]bool{}, Numbers: map[string]string{}})
	ctx.Parents = core.NewParents(map[string]string{"d1": "root", "d2": "root"})
	want := "#block(breakable: false, width: 100%, spacing: ltd-room)[#ltd-aligned-tags((\"(1)\", \"(2)\",), math.equation(block: true, numbering: none, $ x & = y \\\n  a & = b $), (lead, pad) => [$ #h(lead) x & = y & #h(pad) \"(1)\" \\\n  #h(lead) a & = b & #h(pad) \"(2)\" $ <ltd-aligned>])]\n#metadata(none) <eq-x> #metadata(none) <eq-a>"
	got := Display(ctx, core.Env{}, d1)
	if got != want {
		t.Errorf("display = %q, want %q", got, want)
	}
	if !ctx.Consumed("d2") {
		t.Errorf("the follower display was not consumed")
	}
	x, _ := ctx.Labels.Number("eq:x")
	a, _ := ctx.Labels.Number("eq:a")
	if x != "1" || a != "2" {
		t.Errorf("label numbers eq:x=%q eq:a=%q, want eq:x=1 eq:a=2", x, a)
	}
	// One display whose two rows are each numbered merges the same way.
	two := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>(1)</mtext></mtd><mtd><mi>x</mi></mtd></mtr><mtr><mtd intent=":equation-label"><mtext>(2)</mtext></mtd><mtd><mo>[</mo><mi>a</mi></mtd></mtr></mtable></math>`
	solo := &paperdoc.Node{ID: "dm", Type: "math", MathML: &two, Children: []string{"s1", "s2"}}
	sd := &paperdoc.Node{ID: "sd", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: func() *string { id := "dm"; return &id }()}}}
	ctx.Doc.Nodes["dm"], ctx.Doc.Nodes["s1"], ctx.Doc.Nodes["s2"], ctx.Doc.Nodes["sd"] = solo, row("s1", "(1)"), row("s2", "(second note) (2)"), sd
	ctx.Parents = core.NewParents(map[string]string{"d1": "root", "d2": "root", "sd": "root"})
	// A tag carrying words (papers6/0519's annotation tags) prints quoted: bare
	// in math it would be unknown variables and the document would not compile.
	// A bare [ would open a Typst content block and swallow the row break:
	// merged cells quote it (papers/0060).
	if got := Display(ctx, core.Env{}, sd); got != "#block(breakable: false, width: 100%, spacing: ltd-room)[#ltd-aligned-tags((\"(1)\", \"(second note) (2)\",), math.equation(block: true, numbering: none, $ x \\\n  \"[\" a $), (lead, pad) => [$ #h(lead) x & & #h(pad) \"(1)\" \\\n  #h(lead) \"[\" a & & #h(pad) \"(second note) (2)\" $ <ltd-aligned>])]" {
		t.Errorf("single multi-row display = %q", got)
	}
	// A balanced pair in one cell stays bare: quoting it prints the enclosing
	// group with fence parens (papers6/0519's ||_(e [ x ])) and exposes the
	// pair's commas as function-argument separators (papers6/0496). Escaped
	// brackets stay as they are.
	if got, want := quoteBrackets(`||_(e [ x \/ u ])^cal(I) \[`), `||_(e [ x \/ u ])^cal(I) \[`; got != want {
		t.Errorf("quoteBrackets = %q, want %q", got, want)
	}
	// The 0496 shape: a comma inside a balanced pair in frac's second
	// argument is inside the pair, not a separator, and stays bare.
	if got, want := quoteBrackets(`frac(a, N - bb(E) thin [ U^(( k )) | cal(C) , hat(beta)^(( k )) ] + 1)`), `frac(a, N - bb(E) thin [ U^(( k )) | cal(C) , hat(beta)^(( k )) ] + 1)`; got != want {
		t.Errorf("quoteBrackets balanced comma = %q, want %q", got, want)
	}
	// An unbalanced [ is quoted, and a comma at its own level inside a call
	// is escaped so it cannot split the call's arguments; the ] closing it
	// in a later cell is quoted with it (the quoter carries the display).
	quoter := newBracketQuoter()
	if got, want := quoter.quote(`frac(a, [ x , y`), `frac(a, "[" x \, y`; got != want {
		t.Errorf("quoteBrackets unbalanced = %q, want %q", got, want)
	}
	if got, want := quoter.quote(`z , w ] + b)`), `z \, w "]" + b)`; got != want {
		t.Errorf("quoteBrackets closer cell = %q, want %q", got, want)
	}
	// A comma inside a nested group under a quoted [ is no separator and
	// stays bare; a comma at the quoted level after it is escaped.
	if got, want := quoteBrackets(`frac(a, [ x_( u , v ) , y`), `frac(a, "[" x_( u , v ) \, y`; got != want {
		t.Errorf("quoteBrackets nested = %q, want %q", got, want)
	}
	// A fence ] closing a ( stays bare: quoting it uncloses the delimiter
	// (papers/0060's integral_((0,t])), and a [ glued to the ( before it is a
	// fence (integral_([u,oo))), not a content block: quoting it loses the
	// enclosing frac's denominator argument.
	if got, want := quoteBrackets(`integral_(( 0 , t ])`), `integral_(( 0 , t ])`; got != want {
		t.Errorf("quoteBrackets fence = %q, want %q", got, want)
	}
	if got, want := quoteBrackets(`frac(integral_([ u , oo )) b, c)`), `frac(integral_([ u , oo )) b, c)`; got != want {
		t.Errorf("quoteBrackets glued = %q, want %q", got, want)
	}
	// A half-open interval [0,u) inside a call (papers/0101): the [ is a glyph
	// of the interval, the ) that closes it leaves the bracket's level, and
	// the call's own separator after it stays bare — escaping it made frac
	// read the rest as its first argument and fail for a denominator.
	if got, want := quoteBrackets(`frac(2 thin sup_(w in [ 0 , u_(max) )) thin { x } , u)`), `frac(2 thin sup_(w in [ 0 , u_(max) )) thin { x } , u)`; got != want {
		t.Errorf("quoteBrackets half-open = %q, want %q", got, want)
	}
	if got, want := quoteBrackets(`sup_([ 0 , u ) , b)`), `sup_([ 0 , u ) , b)`; got != want {
		t.Errorf("quoteBrackets half-open separator = %q, want %q", got, want)
	}
}

func TestMergedRowTextSides(t *testing.T) {
	cells := func() []string { return []string{"x", "= y"} }
	right := blockTestCtx(core.DocFacts{}, &blockTestHost{page: pagesetup.PageSetup{Width: 595.28, Height: 841.89, Left: 85, Right: 85, Columns: 1}})
	tagged, plain := mergedRowText(right, cells(), `"(1)"`, newBracketQuoter())
	// numberedRows adds the number at the right once all rows are known.
	if tagged != `x & = y` || plain != `x & = y` {
		t.Errorf("right merged row = %q / %q", tagged, plain)
	}
	left := blockTestCtx(core.DocFacts{}, &blockTestHost{page: pagesetup.PageSetup{TagsLeft: true}})
	tagged, plain = mergedRowText(left, cells(), `"(1)"`, newBracketQuoter())
	if tagged != `& "(1)" #h(pad / 2) & x & = y` || plain != `x & = y` {
		t.Errorf("left merged row = %q / %q", tagged, plain)
	}
	// A row with no number has the number's columns too.
	if tagged, _ = mergedRowText(left, cells(), "", newBracketQuoter()); tagged != `& & x & = y` {
		t.Errorf("left merged row without a number = %q", tagged)
	}
	rows := []string{`& "(1)" #h(pad / 2) & x & = y`, `& & z`}
	if centreRows(rows, []int{2, 1}); rows[0] != `& "(1)" #h(pad / 2) & x & = y #h(pad / 2)` || rows[1] != `& & z & #h(pad / 2)` {
		t.Errorf("centred rows = %q", rows)
	}
	// An empty row keeps only its tag on the left (no dangling pad cell).
	tagged, _ = mergedRowText(left, []string{""}, `"(1)"`, newBracketQuoter())
	if tagged != `& "(1)"` {
		t.Errorf("left empty merged row = %q", tagged)
	}
	// The qed mark opposite a left tag keeps the right margin without the tag-width inset.
	tag := "(1)"
	if got := theorems.QedEquation("E", "Q", &tag, false); got != "#ltd-end-marked([E], [Q], tag: [(1)])" {
		t.Errorf("reqno qedEquation loses its tag inset: %s", got)
	}
	if got := theorems.QedEquation("E", "Q", &tag, true); got != "#ltd-end-marked([E], [Q])" {
		t.Errorf("leqno qedEquation should place the mark at the right margin plainly: %s", got)
	}
}

// An alignment with no number keeps its plain columns on a page that numbers on the left.
func TestUnnumberedAlignmentOnALeftNumberedPage(t *testing.T) {
	mathml := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr><mtd><mi>x</mi></mtd><mtd><mi>y</mi></mtd></mtr><mtr><mtd><mi>a</mi></mtd><mtd><mi>b</mi></mtd></mtr></mtable></math>`
	nodes := map[string]*paperdoc.Node{
		"m1": {ID: "m1", Type: "math", MathML: &mathml, Children: []string{"r1", "r2"}},
		"r1": {ID: "r1", Type: "math_row"}, "r2": {ID: "r2", Type: "math_row"},
		"d1": {ID: "d1", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: new("m1")}}},
	}
	ctx := blockTestCtx(core.DocFacts{Nodes: nodes}, &blockTestHost{page: pagesetup.PageSetup{TagsLeft: true}})
	ctx.Labels = core.NewLabels(core.LabelState{Numbers: map[string]string{}, Placed: map[string]string{}, Names: map[string]string{}, Claimed: map[string]bool{}})
	got, ok := mergedDisplay(ctx, core.Env{}, []*paperdoc.Node{nodes["d1"]})
	if !ok || !strings.Contains(got, "$ x & y \\\n  a & b $") {
		t.Errorf("unnumbered alignment = %q, %v", got, ok)
	}
}

// Two equations of one theorem whose numbering changes between them (papers6/1404: (i) read as the
// ninth letter, then (ii)): their numbering #sets are hoisted out of the theorem and collapse into
// the last, so each carries the number it printed.
func TestEquationsInAHoistedBlockCarryTheirOwnNumbering(t *testing.T) {
	ctx := blockTestCtx(core.DocFacts{}, &blockTestHost{})
	ctx.Labels = core.NewLabels(core.LabelState{Numbers: map[string]string{}, Placed: map[string]string{}, Names: map[string]string{}})
	first, second := "(i)", "(ii)"
	ctx.Scope.Nested(func() string { // one content block open, as inside a theorem
		if got := Equation(ctx, core.Env{}, "x", &Tag{Text: first}, ""); !strings.Contains(got, `numbering: _ => "(i)"`) {
			t.Errorf("first equation = %q", got)
		}
		if got := Equation(ctx, core.Env{}, "y", &Tag{Text: second}, ""); !strings.Contains(got, `numbering: _ => "(ii)"`) {
			t.Errorf("second equation = %q", got)
		}
		return ""
	})
}

// A footnote is set with the document's first styles, before the equation numbering's #set:
// a numbered display in it carries its own numbering, so it prints and counts where LaTeX
// counted it (papers2/0442 numbered two lower from (47) on).
func TestEquationInAFootnoteCarriesItsNumbering(t *testing.T) {
	ctx := blockTestCtx(core.DocFacts{}, &blockTestHost{})
	ctx.Labels = core.NewLabels(core.LabelState{Numbers: map[string]string{}, Placed: map[string]string{}, Names: map[string]string{}})
	tag := "(1)"
	if got := Equation(ctx, core.Env{}, "x", &Tag{Text: tag}, ""); got != "#set math.equation(numbering: \"(1)\")\n$ x $" {
		t.Errorf("body equation = %q", got)
	}
	env := core.Env{NoteDepth: 1}
	tag = "(2)"
	if got := Equation(ctx, env, "y", &Tag{Text: tag}, ""); got != `#math.equation(block: true, numbering: _ => "(2)", $y$)` {
		t.Errorf("footnote equation = %q", got)
	}
}

// A math row's recorded tag prints as recorded: bare □ stays bare, "(9a)" keeps its parentheses.
func TestRowTagPrintsAsRecorded(t *testing.T) {
	if got := rowTag(&paperdoc.Node{Tag: new("□")}); got != "□" {
		t.Errorf("bare row tag = %q, want \"□\"", got)
	}
	if got := rowTag(&paperdoc.Node{Tag: new("(9a)")}); got != "(9a)" {
		t.Errorf("parenthesised row tag = %q, want \"(9a)\"", got)
	}
}

func blockTestCtx(facts core.DocFacts, host *blockTestHost) *core.Ctx {
	ctx := core.New(facts, host)
	ctx.Page = host.page
	return ctx
}

// TestDisplayRowsRecoversMathRowsFailure verifies that an unsupported MathML construct inside
// an aligned display records a loss and falls back cleanly instead of panicking out of export.
func TestDisplayRowsRecoversMathRowsFailure(t *testing.T) {
	mathml := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>(1)</mtext></mtd><mtd><maction><mi>x</mi></maction></mtd></mtr></mtable></math>`
	nodes := map[string]*paperdoc.Node{
		"m1": {ID: "m1", Type: "math", MathML: &mathml, Children: []string{"r1"}},
		"r1": {ID: "r1", Type: "math_row", Tag: new("(1)"), HasTag: true},
		"d1": {ID: "d1", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: new("m1")}}},
	}
	ctx := blockTestCtx(core.DocFacts{Nodes: nodes}, &blockTestHost{})
	out := Display(ctx, core.Env{}, nodes["d1"])
	if !strings.Contains(out, `"[formula]"`) {
		t.Errorf("fallback output = %q, want formula placeholder", out)
	}
	if len(ctx.Losses.All()) == 0 {
		t.Errorf("expected recovered loss on Ctx.Losses")
	}
}

// A display's tag is what the spans beside its formula print together, in one font or several (papers6/0519), and a
// letter in the tag is no tag of its own.
func TestSpanTagsJoinTheSpansOfOneTag(t *testing.T) {
	ctx := core.New(core.DocFacts{}, &blockTestHost{})
	spans := func(texts ...string) []*paperdoc.Span {
		result := []*paperdoc.Span{{Type: "math"}}
		for _, text := range texts {
			result = append(result, &paperdoc.Span{Type: "text", Text: &text})
		}
		return result
	}
	for want, texts := range map[string][]string{
		"(Basic rule) (14)": {" (", "Basic rule", ") (14)"}, "(A)": {"(", "A", ")"}, "(3)": {" (3)", " ", "(4)"}, "†": {" ", "†"},
	} {
		if got := spanTags(ctx, spans(texts...), 0); len(got) == 0 || got[0] != want {
			t.Errorf("tags of %q = %q, want %q first", texts, got, want)
		}
	}
	if got := spanTags(ctx, spans("so that ", "we have"), 0); len(got) != 0 {
		t.Errorf("prose is a tag: %q", got)
	}
}
