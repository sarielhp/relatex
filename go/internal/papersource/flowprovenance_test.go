package papersource

import (
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestAddFlowProvenanceNamesTreeEntityAndFormula(t *testing.T) {
	source := &Source{retention: []MathOccurrence{{ID: "m1", Formula: 2}}}
	evidence := ReadingView{
		Blocks:    []ReadingBlockView{{ID: "b1", Entity: 5}},
		Structure: []int64{5},
		Notes: []ReadingNoteView{{
			ID:        1,
			Blocks:    []ReadingBlockView{{ID: "b2", Entity: 6}},
			Structure: []int64{7},
		}},
	}
	tree := []printtree.Entity{
		{ID: 8, Info: map[string]any{"context": float64(5)}},
		{ID: 9, Info: map[string]any{"context": float64(5)}},
		{ID: 10, Info: map[string]any{"context": float64(6)}},
		{ID: 11, Info: map[string]any{"context": float64(7)}},
	}
	block := &paperdoc.Node{Type: "paragraph", Provenance: paperdoc.Provenance{InspectionKey: "b1"}}
	box := &paperdoc.Node{Type: "framed", Provenance: paperdoc.Provenance{InspectionKey: "main/structure:5"}}
	note := &paperdoc.Node{Type: "paragraph", Provenance: paperdoc.Provenance{InspectionKey: "b2"}}
	noteBox := &paperdoc.Node{Type: "framed", Provenance: paperdoc.Provenance{InspectionKey: "1/structure:7"}}
	math := &paperdoc.Node{Type: "math", Provenance: paperdoc.Provenance{InspectionKey: "m1"}}
	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"n1": block, "n1s": box, "n2": note, "n2s": noteBox, "n3": math}}
	source.addFlowProvenance(doc, evidence, tree)
	if got := block.Extra["provenance"].(map[string]any)["entity"]; got != int64(8) {
		t.Fatalf("block entity = %v, want the first tree entity of context 5", got)
	}
	if got := box.Extra["provenance"].(map[string]any)["entity"]; got != int64(8) {
		t.Fatalf("structure entity = %v, want 8", got)
	}
	if got := note.Extra["provenance"].(map[string]any)["entity"]; got != int64(10) {
		t.Fatalf("note block entity = %v", got)
	}
	if got := noteBox.Extra["provenance"].(map[string]any)["entity"]; got != int64(11) {
		t.Fatalf("note structure entity = %v, want 11", got)
	}
	if got := math.Extra["provenance"].(map[string]any)["formula"]; got != int64(2) {
		t.Fatalf("math formula = %v", got)
	}
}

func TestFlowRunsJoinConsecutiveSlotsAcrossPages(t *testing.T) {
	slots := map[reading.SlotKey]string{
		{Owner: 7, Slot: 1, Page: 1}: "b1", {Owner: 7, Slot: 2, Page: 1}: "b1", {Owner: 7, Slot: 3, Page: 2}: "b1",
		{Owner: 7, Slot: 5, Page: 2}: "b1", {Owner: 9, Slot: 1, Page: 2}: "b1",
		{Owner: 7, Slot: 4, Page: 2}: "b2" + reading.TitleSuffix, {Owner: 7, Slot: 6, Page: 2}: "b2",
	}
	runs := flowRuns(slots)
	want := map[string][][3]int64{
		"b1": {{7, 1, 3}, {7, 5, 5}, {9, 1, 1}},
		"b2": {{7, 4, 4}, {7, 6, 6}},
	}
	if !reflect.DeepEqual(runs, want) {
		t.Fatalf("runs = %v, want %v", runs, want)
	}
}

func TestAddFlowProvenanceNamesOnlyBlockNodes(t *testing.T) {
	source := &Source{flowBlocks: map[reading.SlotKey]string{{Owner: 3, Slot: 1, Page: 1}: "b1"}}
	block := &paperdoc.Node{Provenance: paperdoc.Provenance{InspectionKey: "b1", SourceHint: "unavailable"}}
	other := &paperdoc.Node{Provenance: paperdoc.Provenance{InspectionKey: "main/structure:4", SourceHint: "unavailable"}}
	source.addFlowProvenance(&paperdoc.Document{Nodes: map[string]*paperdoc.Node{"n1": block, "n2": other}}, ReadingView{}, nil)
	if got := block.Extra["provenance"].(map[string]any)["flow"]; !reflect.DeepEqual(got, []any{[]any{int64(3), int64(1), int64(1)}}) {
		t.Fatalf("block flow = %v", got)
	}
	if other.Extra["provenance"] != nil {
		t.Fatal("a structure node got a flow")
	}
}
