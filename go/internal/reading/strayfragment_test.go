package reading

import (
	"slices"
	"testing"
)

func strayFragmentEvidence(occurrences [][3]int64) *Evidence {
	e := testEvidence(nil, nil)
	items := func(n int) []*FlowItem { return make([]*FlowItem, n) }
	// Owner 1 is the measured copy (10 items), owner 2 the set copy without its hyphen (9 items).
	e.owners.Set(int64(1), &FlowCandidate{Owner: int64(1), Group: "paragraph", Role: "paragraph", Entity: int64(7), Items: items(10)})
	e.owners.Set(int64(2), &FlowCandidate{Owner: int64(2), Group: "paragraph", Role: "paragraph", Entity: int64(7), Items: items(9)})
	e.owners.Set(int64(3), &FlowCandidate{Owner: int64(3), Group: "paragraph", Role: "paragraph", Entity: int64(7), Items: items(4)})
	for _, occurrence := range occurrences {
		e.input.FlowOccurrences = append(e.input.FlowOccurrences, FlowOccurrence{Owner: occurrence[0], First: occurrence[1], Last: occurrence[2]})
	}
	return e
}

func readOccurrences(t *testing.T, e *Evidence) []string {
	t.Helper()
	ids := []string{}
	for _, row := range e.input.FlowOccurrences {
		owner, _ := e.owners.Get(row.Owner)
		requireReadingSuccess(t, e.trackOwner(owner, row.First, row.Last))
		ids = append(ids, e.proseBlock(owner, int64(1)).ID)
	}
	return ids
}

func TestStrayCopyFragmentStaysInItsParagraph(t *testing.T) {
	e := strayFragmentEvidence([][3]int64{{2, 1, 4}, {1, 5, 5}, {2, 5, 7}, {1, 9, 9}, {2, 8, 9}, {3, 1, 4}})
	got := readOccurrences(t, e)
	want := []string{"b1", "b1", "b1", "b1", "b1", "b2"}
	if !slices.Equal(got, want) {
		t.Errorf("blocks %v, want %v", got, want)
	}
	if len(e.diagnostics) != 0 {
		t.Errorf("diagnostics %v, want none", e.diagnostics)
	}
}

func TestParagraphShippingItsFirstSlotIsNoStrayCopy(t *testing.T) {
	e := strayFragmentEvidence([][3]int64{{2, 1, 4}, {3, 1, 4}, {2, 5, 9}})
	if got, want := readOccurrences(t, e), []string{"b1", "b2", "b3"}; !slices.Equal(got, want) {
		t.Errorf("blocks %v, want %v", got, want)
	}
}
