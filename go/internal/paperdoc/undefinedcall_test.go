package paperdoc

import (
	"testing"
)

// A \cite whose every key is undefined (TeX printed «?», test/cases/20261124-cite-all-undefined) has no
// keys in the evidence: it leaves the graph and its text stays unlinked, while a call with a defined
// key keeps its identity. The projected graph validates (an empty graph is still a graph).
func TestCallWithOnlyUndefinedKeysLeavesTheGraph(t *testing.T) {
	undefined := map[string]any{"type": "text", "text": "?", "citation": int64(1)}
	defined := map[string]any{"type": "text", "text": "[1]", "citation": int64(2)}
	entry := map[string]any{"type": "text", "text": "A.", "bibliography_entry": int64(7)}
	b := &builder{nodes: typedNodes(map[string]any{"p": map[string]any{"content": []any{undefined, defined}}, "bib": map[string]any{"content": []any{entry}}}),
		order: []string{"p", "bib"}}
	b.citations = &CitationInput{
		Status:  "verified",
		Entries: []CitationEntry{{ID: 7, Key: "k1", Number: "1"}},
		Calls:   []CitationCall{{ID: 1, Keys: []string{}, Targets: []int64{}}, {ID: 2, Keys: []string{"k1"}, Targets: []int64{7}}},
	}
	b.pruneUnlinkedCitationsTyped()
	if b.nodes["p"].Content[0].Citation != nil {
		t.Error("the undefined call's text keeps its citation identity")
	}
	if got := b.nodes["p"].Content[1].Citation; got == nil || *got != 2 {
		t.Error("the defined call lost its identity")
	}
	if len(b.citations.Calls) != 1 || b.citations.Calls[0].ID != 2 {
		t.Fatalf("calls = %v", b.citations.Calls)
	}
	if graph := projectCitationsTyped(b.citations, b.nodes, []string{"p", "bib"}); graph == nil {
		t.Fatal("no graph")
	}
}
