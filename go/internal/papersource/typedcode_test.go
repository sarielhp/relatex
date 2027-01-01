package papersource

import (
	"maps"
	"testing"

	"github.com/sarielhp/relatex/internal/reading"
)

// typedLineOf is a flow owner of the listing with an item for each text, one space before every item but the first.
func typedLineOf(owner, listing int64, texts ...string) *reading.FlowCandidate {
	line := &reading.FlowCandidate{Owner: owner, Entity: listing, Group: "paragraph", Role: "code"}
	for _, text := range texts {
		line.Items = append(line.Items, &reading.FlowItem{Type: "text", Text: text, Space: " "})
	}
	return line
}

func TestTypedLinesHaveTheAuthorsBlanks(t *testing.T) {
	prose := typedLineOf(5, 9, "text")
	prose.Role = "paragraph"
	first := typedLineOf(1, 7, "if", "x", ">")
	input := &reading.StreamInput{FlowCandidates: []*reading.FlowCandidate{first, typedLineOf(2, 7, "go"), typedLineOf(3, 8, "end"), prose}}
	spaces := func(pairs ...[2]int64) []any {
		list := []any{}
		for _, pair := range pairs {
			list = append(list, []any{pair[0], pair[1]})
		}
		return list
	}
	line := func(owner, blank int64, spaces []any) map[string]any {
		return map[string]any{"kind": "listing", "type": "line", "owner": owner, "start": int64(1), "blank": blank, "spaces": spaces}
	}
	records := []map[string]any{
		line(1, 0, spaces([2]int64{1, 2}, [2]int64{2, 1}, [2]int64{3, 3})), line(2, 1, spaces([2]int64{1, 6})),
		line(3, 0, spaces([2]int64{1, 4})), line(5, 0, spaces([2]int64{1, 4})), {"kind": "listing", "type": "columns", "entity": int64(70)},
	}
	indentTypedLines(input, bindTypedLines(input, records), records, nil)
	start := func(owner int64) reading.SlotKey { return reading.SlotKey{Owner: owner, Slot: 1} }
	if want := map[reading.SlotKey]int64{start(1): 0, start(2): 4, start(3): 0}; !maps.Equal(input.CodeIndents, want) {
		t.Errorf("indents = %v", input.CodeIndents)
	}
	if want := map[reading.SlotKey]int{start(1): 0, start(2): 1, start(3): 0}; !maps.Equal(input.CodeBlanks, want) {
		t.Errorf("blank lines = %v", input.CodeBlanks)
	}
	text := ""
	for _, item := range first.Items {
		text += item.Space + item.Text
	}
	if text != "if x   >" {
		t.Errorf("line = %q", text)
	}
	if prose.Items[0].Space != " " {
		t.Error("a paragraph's space was changed")
	}
}

func TestTypedCodeStandsOneSpaceBehindItsNumber(t *testing.T) {
	owner := typedLineOf(1, 7, "1", "rule", "if", "x")
	owner.Items[1].Type = "unsupported"
	typedLine{owner: owner, start: 3, spaces: map[int64]int{3: 2, 4: 3}}.space()
	text := ""
	for _, item := range owner.Items[1:] {
		text += item.Space + item.Text
	}
	if text != "rule if   x" {
		t.Errorf("line = %q", text)
	}
}
