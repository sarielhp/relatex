package reading

import (
	"testing"
)

// A deluxetable's label finds no block before the table is projected; after the projection it names
// the one block opening with its caption line, its unresolved diagnostic goes, and its uses link to
// that block (papers2/0372 tab:nightlog).
func TestTableLabelResolvesAfterTheProjection(t *testing.T) {
	label := &LabelRecord{Name: "tab:nightlog", Counter: "table", Number: "4", Anchor: "table.4",
		Entity: int64(74), TargetEntity: int64(0), Seq: int64(10)}
	use := &Span{Type: "reference", ID: "r1", Reference: int64(1), Target: "tab:nightlog", Text: "4", HasText: true}
	paragraph := &Block{ID: "paragraph", Type: "paragraph", Entity: int64(5), Content: []*Span{use}}
	e := testEvidence([]map[string]any{
		{"kind": "reference", "reference": int64(1), "selector": `\@firstoffive`, "target": "tab:nightlog", "seq": int64(20)},
	}, []*Block{paragraph})
	requireReadingSuccess(t, e.resolveLabel("tab:nightlog", label))
	e.resolveReferences()
	if len(e.targets) != 0 || len(e.diagnostics) != 2 {
		t.Fatalf("before the projection: targets %v, diagnostics %v", e.targets, e.diagnostics)
	}
	e.blocks = append(e.blocks, textBlock("caption", "paragraph", int64(74), "Table 4 (continued)"))
	requireReadingSuccess(t, e.resolveProjectedTargets())
	if len(e.targets) != 1 || e.targets[0].Block != "caption" || len(e.diagnostics) != 0 {
		t.Fatalf("after the projection: targets %v, diagnostics %v", e.targets, e.diagnostics)
	}
	if use.TargetBlock != "caption" {
		t.Fatalf("the label's use %+v, want a link to the caption", use)
	}
}
