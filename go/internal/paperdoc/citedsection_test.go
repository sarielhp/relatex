package paperdoc

import "testing"

// A key of the lists of two reference sections leads to the first entry of the call's own section; without a section, or in one whose list
// lacks the key, to the last entry of the key.
func TestTheEntryACallMayLeadTo(t *testing.T) {
	g := &citationGraph{entryIDs: []int64{1, 2, 3, 4}, entries: map[int64]*CitationEntry{
		1: {ID: 1, Key: "a", Section: 2}, 2: {ID: 2, Key: "a", Section: 3}, 3: {ID: 3, Key: "a", Section: 3}, 4: {ID: 4, Key: "b", Section: 4},
	}}
	for section, want := range []int64{3, 3, 1, 2, 3} {
		if got := g.cited(&CitationCall{Section: int64(section)}, "a"); got != want {
			t.Errorf("section %d: entry %d, want %d", section, got, want)
		}
	}
	graph := map[string]any{"entries": []any{map[string]any{"id": int64(1), "key": "a", "number": "1", "section": int64(2)}}, "calls": []any{map[string]any{"id": int64(5), "section": int64(2)}}}
	decoded := CitationGraphFromMap(graph)
	if decoded.Entries[0].Section != 2 || decoded.Calls[0].Section != 2 || asInt(asMap(decoded.Map()["calls"].([]any)[0])["section"]) != 2 {
		t.Errorf("the section is lost: %v", decoded.Map())
	}
}
