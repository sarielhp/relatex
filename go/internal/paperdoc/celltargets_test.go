package paperdoc

import "testing"

func TestCellDestinationsInLabelsAndReferences(t *testing.T) {
	base := "b4"
	target := &targetIn{label: "entry", grid: "t1", cell: "c2", block: &base}
	alias := *target
	alias.label = "equation"
	ordinary := &targetIn{label: "table", block: &base}
	b := newBuilder(BuildInput{Identity: Identity{InputSHA256: "paper"}, Reading: &readingIn{targets: []*targetIn{target, &alias, ordinary}}})
	b.indexCellTargets()
	id := b.uid("table_cell", []any{"t1", "c2"})
	if b.targetID(target) != id || b.targetID(&alias) != id || b.nodes[id].Type != "table_cell" || len(b.nodes) != 1 {
		t.Fatalf("destinations: %v", b.nodes)
	}
	ref := &spanIn{kind: "reference", reference: int64(9), text: new("1"), target: new("entry"), resolved: resolvedIn{block: &base}}
	plain := b.buildUnstyledSpan(ref)
	linked := b.buildUnstyledSpan(&spanIn{kind: "math", link: ref, occurrence: "m1"})
	math := b.buildMathReferences([]*spanIn{ref}, map[any]bool{})
	if *plain.Target != id || *linked.LinkTarget != id || len(math) != 1 || *math[0].Target != id {
		t.Fatal("cell link lost in text or math")
	}
	if b.targetID(ordinary) != b.uid("block", base) || b.referenceTarget("entry", resolvedIn{block: new("b3")}) == id {
		t.Fatal("unrelated block retargeted")
	}
	ref.resolved = resolvedIn{}
	if got := b.buildUnstyledSpan(ref); got.Type != "text" || got.Target != nil {
		t.Fatal("unresolved reference retargeted")
	}
}
