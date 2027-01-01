package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/reading"
)

// xcolor's \fbox draws the four rules of its frame after the text: the lines of the minipage are framed all the same. Lines of no
// minipage, and four rules of two sizes, are left alone.
func TestFrameDrawnAfterItsText(t *testing.T) {
	flow := []any{[]any{int64(9), int64(1), int64(40)}}
	lines := map[reading.SlotKey]bool{{Owner: 9, Slot: 3}: true, {Owner: 9, Slot: 9}: true}
	for name, test := range map[string]struct {
		minipages map[int64]int64
		closing   int
		want      string
	}{
		"in a minipage": {map[int64]int64{9: 5}, -90, "framed"},
		"in no box":     {nil, -90, "paragraph"},
		"two sizes":     {map[int64]int64{9: 5}, -80, "paragraph"},
	} {
		node := frameParagraph("p", flow, "one", "|", "two", 90, test.closing)
		document, size := frameTestDocument(node), len(node.Content)
		s := &Source{tabbingLines: lines, minipages: test.minipages}
		s.frameTabbing(document)
		child := document.Nodes[document.Nodes["root"].Children[0]]
		if child.Type != test.want || test.want == "paragraph" && len(child.Content) != size {
			t.Errorf("%s: a %s with %d spans of %d, want a %s", name, child.Type, len(child.Content), size, test.want)
		}
	}
}
