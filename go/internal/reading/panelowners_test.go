package reading

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
)

func TestPanelMarksFollowTheirRecordedBox(t *testing.T) {
	e := testEvidence(nil, nil)
	e.scopes, _ = newScopes(nil, nil)
	e.scopes.scopes[int64(7)] = &DiagnosticRecord{Code: "float_context", Category: "figure", Seq: int64(10), Entity: int64(7)}
	e.scopes.scopes[int64(8)] = &DiagnosticRecord{Code: "caption_context", Category: "figure", Seq: int64(12), Float: int64(7)}
	e.tree = []printtree.Entity{floatEntity(1, 7), {ID: 2, Parent: 1, Type: "caption", Info: map[string]any{"context": int64(8)}}, {ID: 3, Parent: 2, Type: "minipage"}, {ID: 4, Parent: 2, Type: "picture"}}
	var owners []*FlowCandidate
	for i, test := range []struct {
		box, seq int64
		text     string
	}{{1, 13, "(a)"}, {3, 13, "(b)"}, {1, 13, "(c) (d)"}, {1, 13, "(a) in prose"}, {4, 13, "(a)"}, {0, 13, "(b)"}, {1, 9, "(a)"}} {
		owners = append(owners, &FlowCandidate{Owner: int64(i + 1), Entity: int64(0), Role: "paragraph", HasBox: true, BoxEntity: test.box, Seq: test.seq, Items: labelWords(test.text)})
	}
	result := e.panelOwners(owners)
	for i, want := range []int64{7, 8, 7, 0, 0, 0, 0} {
		if result[i].Entity != want || result[i].Owner != owners[i].Owner || result[i].Items[0] != owners[i].Items[0] || owners[i].Entity != int64(0) {
			t.Errorf("owner %d: %+v", i, result[i])
		}
	}
}

func TestPanelBlocksPreservePrintedOrderAndSeparateFigures(t *testing.T) {
	e := testEvidence(nil, nil)
	e.scopes, _ = newScopes(nil, nil)
	for _, id := range []int64{7, 9} {
		e.scopes.scopes[id] = &DiagnosticRecord{Code: "float_context", Category: "figure", Entity: id, Seq: int64(1)}
		e.tree = append(e.tree, floatEntity(id, id))
	}
	parts := []struct {
		text string
		box  int64
	}{{"Before", 0}, {"(a)", 7}, {"(b)", 7}, {"Between", 0}, {"(a)", 9}, {"After", 0}}
	for i, part := range parts {
		item := &FlowItem{Type: "text", Text: part.text, HasText: true, HasSpace: true}
		e.input.FlowCandidates = append(e.input.FlowCandidates, &FlowCandidate{Items: []*FlowItem{item}, Entity: int64(0),
			Role: "paragraph", Owner: int64(i + 1), Seq: int64(i + 2), BoxEntity: part.box, HasBox: part.box != 0})
	}
	if err := e.initInventories(e.input); err != nil {
		t.Fatal(err)
	}
	for _, flow := range e.input.FlowCandidates {
		owner, _ := e.owners.Get(flow.Owner)
		if err := e.observeItem(owner.Items[0], owner, int64(1)); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.blocks) != len(parts) {
		t.Fatalf("read %d blocks for %d parts", len(e.blocks), len(parts))
	}
	for i, block := range e.blocks {
		if block.Entity != parts[i].box || strings.TrimSpace(printedText(block)) != parts[i].text {
			t.Errorf("block %d has owner %v and text %q", i, block.Entity, printedText(block))
		}
	}
}
