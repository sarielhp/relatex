package reading

import (
	"testing"
)

// A statement that numbers its conditions with a user counter
// (\refstepcounter{blackwellcondition}\label{x}\textup{(\theblackwellcondition)}, arXiv hunt
// 2609.14724) records the counter's anchor with its value, not the number it prints: the label names
// the paragraph that prints "(i)" as a word of its own, and no other number or counter does.
func TestUserCounterLabelNamesTheParagraphPrintingItsNumber(t *testing.T) {
	statement := textBlock("statement", "paragraph", int64(37), "if and only if (i) there exists y, and (ii) a coupling.")
	statement.Owner = int64(70)
	e := testEvidence([]map[string]any{
		{"kind": "flow_candidate", "seq": int64(20), "entity": int64(37), "group": "paragraph", "owner": int64(70)},
	}, []*Block{statement})
	label := &LabelRecord{Name: "eq:one", Counter: "blackwellcondition", Number: "i", Anchor: "blackwellcondition.1",
		Entity: int64(37), TargetEntity: int64(0), Seq: int64(10)}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "statement" {
		t.Fatalf("user counter label targets %v, want the statement", got)
	}
	second := *label
	second.Number, second.Anchor = "ii", "blackwellcondition.2"
	if got := blockIDs(testTargetBlocks(t, e, &second)); len(got) != 1 {
		t.Fatalf("second condition targets %v, want the statement", got)
	}
	// Figure panels set side by side print "(a) (b)" in one paragraph that is neither before nor after the
	// label (arXiv hunt 2611.07389 jheppanel): the one block of the context that prints the number.
	panels := textBlock("panels", "paragraph", int64(32), " (a)  (b)")
	panels.Owner = int64(955)
	side := testEvidence([]map[string]any{
		{"kind": "flow_candidate", "seq": int64(2612), "entity": int64(32), "group": "paragraph", "owner": int64(944)},
		{"kind": "flow_candidate", "seq": int64(2614), "entity": int64(32), "group": "paragraph", "owner": int64(945)},
	}, []*Block{panels})
	panel := &LabelRecord{Name: "beforeborel", Counter: "jheppanel", Number: "a", Anchor: "jheppanel.0.1",
		Entity: int64(32), TargetEntity: int64(0), Seq: int64(2613)}
	if got := blockIDs(testTargetBlocks(t, side, panel)); len(got) != 1 || got[0] != "panels" {
		t.Fatalf("panel label targets %v, want the panels paragraph", got)
	}
	panelC := *panel
	panelC.Number = "c"
	if got := blockIDs(testTargetBlocks(t, side, &panelC)); len(got) != 0 {
		t.Fatalf("an unprinted panel targets %v, want nothing", got)
	}
	otherNum := *label
	otherNum.Number = "iii"
	stdCounter := *label
	stdCounter.Counter, stdCounter.Anchor = "equation", "equation.1"
	for name, other := range map[string]*LabelRecord{
		"another number":     &otherNum,
		"a standard counter": &stdCounter,
	} {
		if got := blockIDs(testTargetBlocks(t, e, other)); len(got) != 0 {
			t.Errorf("%s targets %v, want nothing", name, got)
		}
	}
}

// A label on a user counter that only \pageref uses (the HoTT book's \symlabel:
// \refstepcounter{symindex}\label{x}, books/0007) names the paragraph it runs in, the first one of its
// context recorded after it, though nothing prints its number; so does a label nothing uses when the
// other labels of its counter are used only by \pageref (two \symlabel of books/0007). A \ref of it, or
// no use at all on a counter nothing else proves, leaves it unowned: a numbered element is found by its
// printed number.
func TestPageReferencedCounterLabelNamesItsParagraph(t *testing.T) {
	before := textBlock("before", "paragraph", int64(118), "Earlier words.")
	before.Owner = int64(60)
	own := textBlock("own", "paragraph", int64(118), "This is called judgmental equality.")
	own.Owner = int64(61)
	records := []map[string]any{
		{"kind": "flow_candidate", "seq": int64(10), "entity": int64(118), "group": "paragraph", "owner": int64(60)},
		{"kind": "flow_candidate", "seq": int64(30), "entity": int64(118), "group": "paragraph", "owner": int64(61)},
		{"kind": "reference", "seq": int64(90), "target": "defn:judgmental-equality", "selector": pageSelector},
	}
	label := &LabelRecord{Name: "defn:judgmental-equality", Counter: "symindex", Number: "1", Anchor: "symindex.1",
		Entity: int64(118), TargetEntity: int64(0), Seq: int64(20)}
	evidence := func(rows []map[string]any) *Evidence {
		return testEvidence(rows, []*Block{before, own})
	}
	if got := blockIDs(testTargetBlocks(t, evidence(records), label)); len(got) != 1 || got[0] != "own" {
		t.Fatalf("page anchor targets %v, want its paragraph", got)
	}
	numbered := append(append([]map[string]any{}, records...),
		map[string]any{"kind": "reference", "seq": int64(91), "target": "defn:judgmental-equality", "selector": `\@firstoffive`})
	unused := &LabelRecord{Name: "list_constructors", Counter: "symindex", Number: "2", Anchor: "symindex.2",
		Entity: int64(118), TargetEntity: int64(0), Seq: int64(20)}
	siblings := append(append([]map[string]any{}, records...), map[string]any{"kind": "label", "name": "defn:judgmental-equality", "counter": "symindex"},
		map[string]any{"kind": "label", "name": "list_constructors", "counter": "symindex"})
	if got := blockIDs(testTargetBlocks(t, evidence(siblings), unused)); len(got) != 1 || got[0] != "own" {
		t.Errorf("unused label of a page-anchor counter targets %v, want its paragraph", got)
	}
	for name, rows := range map[string][]map[string]any{"a \\ref use": numbered, "no use": records[:2]} {
		if got := blockIDs(testTargetBlocks(t, evidence(rows), label)); len(got) != 0 {
			t.Errorf("%s: targets %v, want nothing", name, got)
		}
	}
}
