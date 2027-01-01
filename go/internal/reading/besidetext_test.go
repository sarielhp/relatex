package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// A notice the class put at the foot of the page was built before the paragraph in front of the one that it ships in;
// a paragraph of a box inside the broken paragraph was built after that one.
func TestBesideText(t *testing.T) {
	const intro, broken = int64(20), int64(30)
	for _, test := range []struct {
		name    string
		owner   int64
		context int64
		want    bool
	}{
		{"a notice of the title", 10, 0, true},
		{"a box in the paragraph", 25, 0, false},
		{"the body of a box, built before its title", 10, 5, false},
		{"a paragraph after it", 40, 0, false},
	} {
		e := &Evidence{owners: omap.New[any, *FlowCandidate](), input: &StreamInput{FlowOccurrences: []FlowOccurrence{
			{Owner: intro, First: 1, Last: 2}, {Owner: broken, First: 1, Last: 1}, {Owner: test.owner, First: 1, Last: 2},
			{Owner: broken, First: 2, Last: 2}}}}
		for id, context := range map[int64]int64{intro: 3, broken: 3, test.owner: test.context} {
			e.owners.Set(id, &FlowCandidate{Seq: id, HasSeq: true, Owner: id, Entity: context, Group: "paragraph"})
		}
		if got := e.besideText()[test.owner]; got != test.want {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}
