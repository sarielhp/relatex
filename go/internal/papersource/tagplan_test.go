package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func strp(s string) *string { return &s }

// tagPlanIndex is an owner index over one block "n-tag" printing text, then the inner
// formula math (MathML x or an accented x), then more text.
func tagPlanIndex(before, math, after string) *ownerIndex {
	mathML := "<math><mi>" + math + "</mi></math>"
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-tag": {Type: "display_math", Provenance: paperdoc.Provenance{InspectionKey: "b1"}, Content: []*paperdoc.Span{
			{Type: "text", Text: strp(before)}, {Type: "math", Node: strp("n-in")}, {Type: "text", Text: strp(after)}}},
		"n-in": {Type: "math", MathML: &mathML, Provenance: paperdoc.Provenance{InspectionKey: "tagf-1-2-7"}},
	}}
	return newOwnerIndex(document, nil, nil, nil)
}

// The "x" of the tag word "max" prints before the inner $x$: only the glyph at the
// formula's own position binds to its node, the word's glyph stays on the block.
func TestTagPlanWordGlyphDoesNotTakeInnerFormula(t *testing.T) {
	index := tagPlanIndex(" max ", "x", " rule")
	var got []string
	for _, glyph := range []string{"m", "a", "x", "x", "r", "u", "l", "e"} {
		got = append(got, index.tagPlans["n-tag"].claim(7, descentText(glyph)))
	}
	want := []string{"", "", "", "n-in", "", "", "", ""}
	for at := range want {
		if got[at] != want[at] {
			t.Fatalf("glyph %d: %q, want %q (all %v)", at, got[at], want[at], got)
		}
	}
}

// An empty text (a space, a glyph folding to space) binds nothing.
func TestTagPlanEmptyTextBindsNothing(t *testing.T) {
	index := tagPlanIndex("", "x", "")
	for _, text := range []string{"", " ", " "} {
		if got := index.tagPlans["n-tag"].claim(7, descentText(text)); got != "" {
			t.Fatalf("text %q bound %q", text, got)
		}
	}
	if got := index.tagPlans["n-tag"].claim(7, "x"); got != "n-in" {
		t.Fatalf("the formula's own glyph bound %q", got)
	}
}

// A macron glyph can precede its base in the trace: both bind to the accented formula.
func TestTagPlanAccentGlyphBeforeBase(t *testing.T) {
	index := tagPlanIndex(" a ", "x̄", " b")
	plan := index.tagPlans["n-tag"]
	got := []string{plan.claim(7, descentText("a")), plan.claim(7, descentText("¯")), plan.claim(7, descentText("x")), plan.claim(7, descentText("b"))}
	want := []string{"", "n-in", "n-in", ""}
	for at := range want {
		if got[at] != want[at] {
			t.Fatalf("glyph %d: %q, want %q (all %v)", at, got[at], want[at], got)
		}
	}
}

// A block with no dismantled tag has no plan, and a nil plan claims nothing.
func TestTagPlanAbsentForOrdinaryBlock(t *testing.T) {
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-par": {Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: strp("x")}}},
	}}
	index := newOwnerIndex(document, nil, nil, nil)
	if index.tagPlans["n-par"] != nil || index.tagPlans["n-par"].claim(7, "x") != "" {
		t.Fatal("an ordinary block has a tag plan")
	}
}
