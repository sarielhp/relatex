package papersource

import "testing"

// Tag "$x$ max": when the inner x's glyph never arrives, the word's glyphs m, a, x
// must not fall back to the child's position.
func TestTagPlanWordGlyphNeverFallsBackToChild(t *testing.T) {
	index := tagPlanIndex("", "x", " max")
	plan := index.tagPlans["n-tag"]
	for _, glyph := range []string{"m", "a", "x"} {
		if got := plan.claim(7, glyph); got != "" {
			t.Fatalf("word glyph %q bound %q", glyph, got)
		}
	}
	// A duplicated or split glyph arriving after the word is complete binds nothing either.
	if got := plan.claim(7, "x"); got != "" {
		t.Fatalf("duplicate glyph bound %q", got)
	}
}

// A glyph of another formula (the host row's own x) before the tag neither takes the
// child nor consumes a plan position.
func TestTagPlanIgnoresOtherFormulaGlyphs(t *testing.T) {
	index := tagPlanIndex("", "x", " max")
	plan := index.tagPlans["n-tag"]
	if got := plan.claim(8, "x"); got != "" {
		t.Fatalf("host formula glyph bound %q", got)
	}
	if got := plan.claim(7, "x"); got != "n-in" {
		t.Fatalf("the child's own glyph bound %q after a host glyph", got)
	}
}
