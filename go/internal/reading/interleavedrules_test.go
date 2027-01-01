package reading

import "testing"

func testRuleItem(height int64, space string) *FlowItem {
	return &FlowItem{
		Type: "unsupported", Text: "[rule]", HasText: true,
		Width: int64(10626690), HasWidth: true, Height: height, Depth: int64(0),
		Space: space, HasSpace: space != "",
	}
}

func testTextItem(text string) *FlowItem {
	return &FlowItem{Type: "text", Text: text, HasText: true}
}

func blockSummary(block *Block) string {
	out := ""
	for _, sp := range block.Content {
		switch sp.Type {
		case "rule":
			out += "[R]"
		case "text":
			out += sp.Text
		}
	}
	return out
}

func TestSideBySideAlgorithmMinipageRules(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "seq": int64(1), "entity": int64(1), "parent": int64(0), "role": "paragraph"},
		{"kind": "float", "type": "context", "seq": int64(2), "entity": int64(1), "parent": int64(0),
			"category": "algorithm", "source": "latex-float-environment-hooks"},
		{"kind": "context", "seq": int64(3), "entity": int64(2), "parent": int64(0), "role": "paragraph"},
		{"kind": "caption", "type": "context", "seq": int64(4), "entity": int64(2), "parent": int64(0),
			"category": "algorithm", "float": int64(1), "numbered": true, "source": "caption-package-public-hooks"},
		{"kind": "context", "seq": int64(5), "entity": int64(3), "parent": int64(0), "role": "paragraph"},
		{"kind": "float", "type": "context", "seq": int64(6), "entity": int64(3), "parent": int64(0),
			"category": "algorithm", "source": "latex-float-environment-hooks"},
		{"kind": "context", "seq": int64(7), "entity": int64(4), "parent": int64(0), "role": "paragraph"},
		{"kind": "caption", "type": "context", "seq": int64(8), "entity": int64(4), "parent": int64(0),
			"category": "algorithm", "float": int64(3), "numbered": true, "source": "caption-package-public-hooks"},
	}
	e := newTestEvidence(t, records, nil, &MathRetention{Occurrences: []RetentionOccurrence{}})
	rules := &FlowCandidate{Owner: int64(47), Entity: int64(0), Seq: int64(20), Group: "paragraph", Role: "paragraph",
		Items: []*FlowItem{
			testRuleItem(52429, " "), testRuleItem(26214, ""), testRuleItem(26214, " "),
			testRuleItem(52429, " "), testRuleItem(26214, ""), testRuleItem(26214, ""),
		}}
	before := &FlowCandidate{Owner: int64(8), Entity: int64(0), Seq: int64(9), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("Before")}}
	cap1 := &FlowCandidate{Owner: int64(11), Entity: int64(2), Seq: int64(10), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("Alg1")}}
	step1 := &FlowCandidate{Owner: int64(16), Entity: int64(1), Seq: int64(11), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("S1")}}
	cap2 := &FlowCandidate{Owner: int64(30), Entity: int64(4), Seq: int64(12), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("Alg2")}}
	step2 := &FlowCandidate{Owner: int64(35), Entity: int64(3), Seq: int64(13), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("S2")}}
	after := &FlowCandidate{Owner: int64(48), Entity: int64(0), Seq: int64(21), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("After")}}
	for _, owner := range []*FlowCandidate{before, cap1, step1, cap2, step2, rules, after} {
		e.owners.Set(owner.Owner, owner)
	}
	e.input.FlowOccurrences = []FlowOccurrence{
		{Seq: 100, Owner: int64(8), Page: int64(1), First: 1, Last: 1},
		{Seq: 101, Owner: int64(47), Page: int64(1), First: 1, Last: 1},
		{Seq: 102, Owner: int64(11), Page: int64(1), First: 1, Last: 1},
		{Seq: 103, Owner: int64(47), Page: int64(1), First: 2, Last: 2},
		{Seq: 104, Owner: int64(16), Page: int64(1), First: 1, Last: 1},
		{Seq: 105, Owner: int64(47), Page: int64(1), First: 3, Last: 4},
		{Seq: 106, Owner: int64(30), Page: int64(1), First: 1, Last: 1},
		{Seq: 107, Owner: int64(47), Page: int64(1), First: 5, Last: 5},
		{Seq: 108, Owner: int64(35), Page: int64(1), First: 1, Last: 1},
		{Seq: 109, Owner: int64(47), Page: int64(1), First: 6, Last: 6},
		{Seq: 110, Owner: int64(48), Page: int64(1), First: 1, Last: 1},
	}
	for _, occ := range e.input.FlowOccurrences {
		requireReadingSuccess(t, e.observe(occ))
	}
	want := []struct {
		entity int64
		text   string
	}{
		{0, "Before"},
		{1, " [R]"},
		{2, "Alg1[R]"},
		{1, "S1 [R]"},
		{3, " [R]"},
		{4, "Alg2[R]"},
		{3, "S2[R]"},
		{0, "After"},
	}
	if len(e.blocks) != len(want) {
		t.Fatalf("got %d blocks, want %d", len(e.blocks), len(want))
	}
	for i, w := range want {
		if gotEnt, gotText := asInt(e.blocks[i].Entity), blockSummary(e.blocks[i]); gotEnt != w.entity || gotText != w.text {
			t.Errorf("block[%d]: got entity=%d text=%q, want entity=%d text=%q", i, gotEnt, gotText, w.entity, w.text)
		}
	}
	slots := e.SlotBlocks()
	for slot, wantBlock := range map[int64]string{
		1: e.blocks[1].ID, 2: e.blocks[2].ID, 3: e.blocks[3].ID,
		4: e.blocks[4].ID, 5: e.blocks[5].ID, 6: e.blocks[6].ID,
	} {
		if got := slots[SlotKey{47, slot, 1}]; got != wantBlock {
			t.Errorf("slot %d mapped to %q, want %q", slot, got, wantBlock)
		}
	}
}

func TestAlgorithm2eMinipageCaptionRuleOrder(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "seq": int64(1), "entity": int64(1), "parent": int64(0), "role": "paragraph"},
		{"kind": "caption", "type": "context", "seq": int64(2), "entity": int64(1), "parent": int64(0),
			"category": "algocf", "float": int64(0), "numbered": true, "source": "caption-package-public-hooks"},
		{"kind": "context", "seq": int64(3), "entity": int64(2), "parent": int64(0), "role": "paragraph"},
		{"kind": "caption", "type": "context", "seq": int64(4), "entity": int64(2), "parent": int64(0),
			"category": "algocf", "float": int64(0), "numbered": true, "source": "caption-package-public-hooks"},
	}
	e := newTestEvidence(t, records, nil, &MathRetention{Occurrences: []RetentionOccurrence{}})
	rules := &FlowCandidate{Owner: int64(13), Entity: int64(0), Seq: int64(20), Group: "paragraph", Role: "paragraph",
		Items: []*FlowItem{
			testRuleItem(52429, ""), testRuleItem(52429, ""), testRuleItem(52429, ""),
			testRuleItem(52429, ""), testRuleItem(52429, ""), testRuleItem(52429, ""),
		}}
	cap1 := &FlowCandidate{Owner: int64(6), Entity: int64(1), Seq: int64(10), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("Cap1")}}
	s1 := &FlowCandidate{Owner: int64(8), Entity: int64(0), Seq: int64(11), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("Step1")}}
	cap2 := &FlowCandidate{Owner: int64(9), Entity: int64(2), Seq: int64(12), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("Cap2")}}
	s2 := &FlowCandidate{Owner: int64(10), Entity: int64(0), Seq: int64(13), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("Step2")}}
	for _, owner := range []*FlowCandidate{cap1, s1, cap2, s2, rules} {
		e.owners.Set(owner.Owner, owner)
	}
	e.input.FlowOccurrences = []FlowOccurrence{
		{Seq: 30, Owner: int64(13), Page: int64(1), First: 1, Last: 1},
		{Seq: 31, Owner: int64(6), Page: int64(1), First: 1, Last: 1},
		{Seq: 32, Owner: int64(13), Page: int64(1), First: 2, Last: 2},
		{Seq: 33, Owner: int64(8), Page: int64(1), First: 1, Last: 1},
		{Seq: 34, Owner: int64(13), Page: int64(1), First: 3, Last: 4},
		{Seq: 35, Owner: int64(9), Page: int64(1), First: 1, Last: 1},
		{Seq: 36, Owner: int64(13), Page: int64(1), First: 5, Last: 5},
		{Seq: 37, Owner: int64(10), Page: int64(1), First: 1, Last: 1},
		{Seq: 38, Owner: int64(13), Page: int64(1), First: 6, Last: 6},
	}
	for _, occ := range e.input.FlowOccurrences {
		requireReadingSuccess(t, e.observe(occ))
	}
	want := []string{"[R]", "Cap1[R]", "Step1[R]", "[R]", "Cap2[R]", "Step2[R]"}
	if len(e.blocks) != len(want) {
		t.Fatalf("got %d blocks, want %d", len(e.blocks), len(want))
	}
	for i, w := range want {
		if got := blockSummary(e.blocks[i]); got != w {
			t.Errorf("block[%d]: got %q, want %q", i, got, w)
		}
	}
}

func TestUnrelatedRuleBeforeFloatStaysInMain(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "seq": int64(1), "entity": int64(1), "parent": int64(0), "role": "paragraph"},
		{"kind": "float", "type": "context", "seq": int64(2), "entity": int64(1), "parent": int64(0),
			"category": "figure", "source": "latex-float-environment-hooks"},
	}
	e := newTestEvidence(t, records, nil, &MathRetention{Occurrences: []RetentionOccurrence{}})
	rule := &FlowCandidate{Owner: int64(5), Entity: int64(0), Seq: int64(3), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testRuleItem(26214, "")}}
	fig := &FlowCandidate{Owner: int64(6), Entity: int64(1), Seq: int64(4), Group: "paragraph", Role: "paragraph", Items: []*FlowItem{testTextItem("Fig")}}
	e.owners.Set(rule.Owner, rule)
	e.owners.Set(fig.Owner, fig)
	e.input.FlowOccurrences = []FlowOccurrence{
		{Seq: 10, Owner: int64(5), Page: int64(1), First: 1, Last: 1},
		{Seq: 11, Owner: int64(6), Page: int64(1), First: 1, Last: 1},
	}
	for _, occ := range e.input.FlowOccurrences {
		requireReadingSuccess(t, e.observe(occ))
	}
	if len(e.blocks) != 2 || asInt(e.blocks[0].Entity) != 0 || asInt(e.blocks[1].Entity) != 1 {
		t.Fatalf("unrelated rule joined float: entities=%d,%d", asInt(e.blocks[0].Entity), asInt(e.blocks[1].Entity))
	}
}
