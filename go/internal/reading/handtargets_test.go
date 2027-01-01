package reading

import "testing"

// A target before a theorem or a list leads into it, whatever float stands between; one within a paragraph or before a note does not.
func TestAHandSetTargetLeadsIntoTheTheoremItStandsBefore(t *testing.T) {
	contexts := []ContextRecord{{Entity: int64(1), Role: "section"}, {Entity: int64(2), Parent: int64(1), Role: "paragraph"},
		{Entity: int64(6), Parent: int64(1), Role: "theorem"}, {Entity: int64(7), Parent: int64(1), Role: "paragraph"},
		{Entity: int64(8), Parent: int64(2), Role: "footnote"}, {Entity: int64(9), Parent: int64(8), Role: "list_item"},
		{Entity: int64(10), Parent: int64(6), Role: "ordered_list"}, {Entity: int64(11), Parent: int64(10), Role: "list_item"}}
	e := &Evidence{input: &StreamInput{Contexts: contexts}}
	for entity, want := range map[int64]bool{6: true, 11: true, 7: false, 9: false, 8: false, 99: false} {
		if got := e.opensInText(entity, int64(2)); got != want {
			t.Errorf("context %d: %v", entity, got)
		}
	}
}
