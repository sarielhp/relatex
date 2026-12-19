package core

import "testing"

// The index names labels and their targets; moving targets keeps their order after the receiver's own.
func TestLabelIndexAndMovedTargets(t *testing.T) {
	labels := &Labels{}
	labels.Reset()
	labels.Define("a", "lab-a")
	labels.Target("n1", "a")
	labels.Target("n2", "b")
	labels.MoveTargets("n2", "n1")
	if got := labels.Of("n1"); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("Of(n1) = %v, want [a b]", got)
	}
	if labels.Of("n2") != nil {
		t.Fatal("n2 kept its labels")
	}
	if typst, ok := labels.Lookup("a"); !ok || typst != "lab-a" || labels.Typst("b") != "" || labels.Count() != 1 {
		t.Fatalf("Lookup(a) = %q %v, Typst(b) = %q, Count = %d", typst, ok, labels.Typst("b"), labels.Count())
	}
}

// A pass's placements become the next pass's Before; numbers and merges last the whole rendering.
func TestPlacementsShiftByPass(t *testing.T) {
	labels := &Labels{}
	if labels.Numbering() {
		t.Fatal("numbering before BeginRender")
	}
	labels.BeginRender()
	labels.BeginPass()
	labels.Place("a", "anchor")
	labels.SetNumber("a", "3")
	labels.Merge("k")
	labels.BeginPass()
	if _, ok := labels.Placed("a"); ok || labels.Before("a") != "anchor" {
		t.Fatalf("after the pass: placed %v, before %q", labels.Placements(), labels.Before("a"))
	}
	if number, ok := labels.Number("a"); !ok || number != "3" || !labels.Merged("k") {
		t.Fatalf("Number(a) = %q %v, Merged(k) = %v", number, ok, labels.Merged("k"))
	}
}

// Claims are forgotten when a pass resets them; a seeded state is used as given.
func TestClaimsAndSeededState(t *testing.T) {
	labels := NewLabels(LabelState{Claimed: map[string]bool{"x": true}, Before: map[string]string{"y": "element"}})
	if !labels.Claimed("x") || labels.Before("y") != "element" {
		t.Fatal("seeded state not used")
	}
	labels.ResetClaims()
	labels.Claim("z")
	if labels.Claimed("x") || !labels.Claimed("z") {
		t.Fatal("ResetClaims kept an old claim or lost the new one")
	}
}

// A node's own label is its first unclaimed one; a label suffix places the label once, as an element unless the
// number LaTeX gave it (none in these facts) differs from the one printed.
func TestOwnLabelAndLabelSuffix(t *testing.T) {
	ctx := New(DocFacts{}, nil)
	ctx.Labels = NewLabels(LabelState{
		Names:    map[string]string{"a": "a", "b": "b", "c": "c"},
		Numbers:  map[string]string{},
		Placed:   map[string]string{},
		Before:   map[string]string{},
		ByTarget: map[string][]string{"n": {"a", "b"}},
		Merged:   map[string]bool{},
		Claimed:  map[string]bool{"a": true},
	})
	if own := ctx.Labels.Own("n"); own != "b" {
		t.Fatalf("Own = %q, want b", own)
	}
	nine := "9"
	if got := ctx.LabelSuffix("b", true, nil); got != " <b>" {
		t.Fatalf("LabelSuffix = %q", got)
	}
	if got := ctx.LabelSuffix("b", true, nil); got != "" {
		t.Fatalf("second LabelSuffix = %q, want none", got)
	}
	ctx.LabelSuffix("c", true, &nine)
	placed := ctx.Labels.Placements()
	if placed["b"] != "element" || placed["c"] != "anchor" || ctx.LabelSuffix("", true, nil) != "" {
		t.Fatalf("placements %v", placed)
	}
}

func TestLabelReaderAndAnchorPlacer(t *testing.T) {
	ctx := New(DocFacts{}, nil)
	ctx.Labels = NewLabels(LabelState{
		Names:    map[string]string{"a": "lab-a", "b": "lab-b"},
		Numbers:  map[string]string{"a": "2"},
		Placed:   map[string]string{},
		Before:   map[string]string{"a": "element"},
		ByTarget: map[string][]string{"n": {"a", "b"}},
		Merged:   map[string]bool{"m": true},
		Claimed:  map[string]bool{"a": true},
	})
	reader := ctx.LabelReader()
	if reader.Count() != 2 || reader.Typst("a") != "lab-a" || reader.Own("n") != "b" {
		t.Fatalf("reader mismatch: count=%d typst=%q own=%q", reader.Count(), reader.Typst("a"), reader.Own("n"))
	}
	if got, ok := reader.Number("a"); !ok || got != "2" || !reader.Numbering() || !reader.Merged("m") || !reader.Claimed("a") {
		t.Fatalf("reader state mismatch: number=%q/%v", got, ok)
	}
	if reader.Before("a") != "element" || reader.Equation("a") {
		t.Fatalf("reader before/equation mismatch")
	}
	placer := ctx.AnchorPlacer()
	if got := placer.Anchors("n"); got != "#metadata(none) <lab-b>" {
		t.Fatalf("Anchors(n) = %q, want #metadata(none) <lab-b>", got)
	}
	if got := placer.AnchorsOf([]string{"b"}, ""); got != "" {
		t.Fatalf("second AnchorsOf(b) = %q, want empty", got)
	}
	if placed, ok := reader.Placed("b"); !ok || placed != "anchor" {
		t.Fatalf("Placed(b) = %q/%v, want anchor/true", placed, ok)
	}
}
