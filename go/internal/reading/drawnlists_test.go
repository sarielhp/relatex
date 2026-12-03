package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/structure"

	"github.com/sarielhp/relatex/internal/areas"
)

// drawnListRecords is an enumerate of two items set in picture 5 (papers4/1538's shape): each item's label box,
// an hbox naming the picture, and its paragraph flow.
func drawnListRecords() []map[string]any {
	text := func(s string) map[string]any { return map[string]any{"type": "text", "text": s} }
	graphic := map[string]any{"type": "graphic", "graphic": int64(5)}
	return []map[string]any{
		{"kind": "context", "entity": int64(15), "role": "ordered_list", "parent": int64(3)},
		{"kind": "context", "entity": int64(16), "role": "list_item", "parent": int64(15)},
		{"kind": "flow_candidate", "entity": int64(16), "role": "list_item", "items": []any{text("1"), text(".")}},
		{"kind": "candidate", "entity": int64(16), "text": "1. "},
		{"kind": "flow_candidate", "entity": int64(16), "role": "list_item", "items": []any{graphic, text("a")}},
		{"kind": "candidate", "entity": int64(16), "text": "extracts  acoustic"},
		{"kind": "context", "entity": int64(17), "role": "list_item", "parent": int64(15)},
		{"kind": "candidate", "entity": int64(17), "text": "2. "},
		{"kind": "flow_candidate", "entity": int64(17), "role": "list_item", "items": []any{graphic, text("b")}},
		{"kind": "candidate", "entity": int64(17), "text": "builds models"},
		{"kind": "flow_candidate", "entity": int64(40), "role": "paragraph", "items": []any{map[string]any{"type": "graphic", "graphic": int64(9)}}},
	}
}

// drawnTree places list context 15 in picture 5 (treed) or nowhere.
type drawnTree struct{ treed, drawn bool }

func (d drawnTree) Treed() bool { return d.treed }

func (d drawnTree) DrawnIn(context int64) (int64, bool) {
	if d.drawn && context == 15 {
		return 5, true
	}
	return 0, false
}

func drawnEvidence(tree areas.Lists, discarded ...int64) *Evidence {
	e := testEvidence(drawnListRecords(), nil)
	e.listTree = tree
	e.structure = &structure.Result{DiscardedEntities: discarded}
	return e
}

// A list the print tree sets inside a picture, with no document node, is declared with its printed text; a list
// with a node, one the tree sets in no picture, or one whose item holds a formula (no exact text) is not. Without a
// tree no list is placed and the lists are declared untreed once.
func TestDeclareDrawnLists(t *testing.T) {
	e := drawnEvidence(drawnTree{treed: true, drawn: true}, int64(15), int64(16), int64(17))
	e.declareDrawnLists()
	if len(e.diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, want one", e.diagnostics)
	}
	got := e.diagnostics[0]
	if got.Code != "list_in_drawing" || got.List != int64(15) || got.Picture != "5" || got.Items != 2 ||
		got.Text != "1. extracts acoustic 2. builds models" {
		t.Fatalf("diagnostic = %+v", got)
	}
	kept := drawnEvidence(drawnTree{treed: true, drawn: true})
	kept.declareDrawnLists()
	if len(kept.diagnostics) != 0 {
		t.Fatalf("a list with a node is declared: %v", kept.diagnostics)
	}
	text := drawnEvidence(drawnTree{treed: true}, int64(15))
	text.declareDrawnLists()
	if len(text.diagnostics) != 0 {
		t.Fatalf("a list in no picture is declared: %v", text.diagnostics)
	}
	math := drawnEvidence(drawnTree{treed: true, drawn: true}, int64(15))
	math.input.FlowCandidates = append(math.input.FlowCandidates, &FlowCandidate{
		Entity: int64(17), Role: "list_item", Items: []*FlowItem{{Type: "math", Formula: int64(1)}},
	})
	math.declareDrawnLists()
	if len(math.diagnostics) != 0 {
		t.Fatalf("a list with an unresolved formula is declared: %v", math.diagnostics)
	}
	retained := drawnEvidence(drawnTree{treed: true, drawn: true}, int64(15), int64(16), int64(17))
	retained.input.Maths = []MathRecord{{Formula: int64(1), MathML: `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>𝑥</mi><mn>2</mn></msup></math>`}}
	retained.input.FlowCandidates = []*FlowCandidate{
		{Entity: int64(16), Group: "hbox", Role: "list_item", ItemLabel: true, Items: []*FlowItem{{Type: "text", Text: "1"}, {Type: "text", Text: "."}}},
		{Entity: int64(16), Group: "math", Role: "list_item", Items: []*FlowItem{{Type: "math", Formula: int64(1)}}},
		{Entity: int64(16), Group: "paragraph", Role: "list_item", Items: []*FlowItem{
			{Type: "text", Text: "first"}, {Type: "math", Formula: int64(1), Space: " "}, {Type: "text", Text: "step", Space: " "},
		}},
		{Entity: int64(17), Group: "hbox", Role: "list_item", ItemLabel: true, Items: []*FlowItem{{Type: "text", Text: "2"}, {Type: "text", Text: "."}}},
		{Entity: int64(17), Group: "paragraph", Role: "list_item", Items: []*FlowItem{{Type: "text", Text: "second"}, {Type: "text", Text: "step", Space: " "}}},
	}
	retained.input.Candidates = []CandidateRecord{
		{Entity: int64(17), Text: "2."},
		{Entity: int64(17), Text: "second step"},
	}
	retained.declareDrawnLists()
	if len(retained.diagnostics) != 1 || retained.diagnostics[0].Text != "1. first 𝑥2 step 2.second step" {
		t.Fatalf("retained formula diagnostic = %+v", retained.diagnostics)
	}
	untreed := drawnEvidence(areas.NoLists{}, int64(15))
	untreed.declareDrawnLists()
	if len(untreed.diagnostics) != 1 || untreed.diagnostics[0].Code != "list_membership_untreed" ||
		untreed.diagnostics[0].Lists != 1 {
		t.Fatalf("untreed: %v", untreed.diagnostics)
	}
}
