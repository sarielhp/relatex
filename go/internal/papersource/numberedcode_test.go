package papersource

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

const (
	codeFont   = int64(5)
	numberFont = int64(6)
)

// numberedBox is a box TeX read as paragraph 90 of box 3: rows of code, each a paragraph of its own (owners from 11) with
// its number behind it, as lineno sets them.
func numberedBox(rows []string) (*reading.StreamInput, []map[string]any) {
	items := []*reading.FlowItem{}
	records := []map[string]any{
		{"kind": "font", "type": "declared", "font": codeFont, "style": map[string]any{"generic": "monospace"}},
		{"kind": "font", "type": "declared", "font": numberFont, "style": map[string]any{"generic": "sans-serif"}},
	}
	previous := int64(0)
	for index, row := range rows {
		if row != "" {
			owner := int64(11 + index)
			records = append(records, map[string]any{"kind": "flow_candidate", "owner": owner},
				map[string]any{"kind": "candidate", "candidate": owner - 7, "text": row})
			if previous != 0 {
				records = append(records, map[string]any{"kind": "slot_fact", "type": "paragraph_boundary", "owner": int64(90),
					"slot": int64(len(items) + 1), "previous_owner": previous, "next_owner": owner})
			}
			previous = owner
			for _, letter := range strings.ReplaceAll(row, " ", "") {
				items = append(items, &reading.FlowItem{Type: "text", Text: string(letter), Style: codeFont})
			}
		}
		for _, digit := range strconv.Itoa(9 + index) {
			items = append(items, &reading.FlowItem{Type: "text", Text: string(digit), Style: numberFont})
			records = append(records, map[string]any{"code": "excluded_page_decoration", "owner": int64(90), "slot": int64(len(items)),
				"candidate": int64(200 + index), "text": string(digit)})
		}
	}
	paragraph := &reading.FlowCandidate{Owner: int64(90), Entity: int64(2), BoxEntity: 3, Group: "paragraph", Role: "paragraph", Items: items}
	return &reading.StreamInput{
		Contexts:       []reading.ContextRecord{{Entity: int64(1), Role: "section"}, {Entity: int64(2), Parent: int64(1), Role: "paragraph"}},
		FlowCandidates: []*reading.FlowCandidate{paragraph},
	}, records
}

func TestNumberedCodeIsAListing(t *testing.T) {
	input, records := numberedBox([]string{"def f", "  go", "", "end"})
	tree, err := (&Source{}).bindNumberedCode(input, records, []printtree.Entity{{ID: 3, Type: "float"}})
	if err != nil {
		t.Fatal(err)
	}
	if code := input.FlowCandidates[0]; code.Role != "code" || code.Entity != int64(3) {
		t.Errorf("role %s of entity %v, want code of 3", code.Role, code.Entity)
	}
	if context := input.Contexts[2]; context.Parent != int64(1) || context.Role != "code" {
		t.Errorf("context = %+v, want a listing beside the paragraph", context)
	}
	if added := tree[1]; added.ID != 4 || added.Type != "listing" || added.Parent != 3 || added.Context() != 3 {
		t.Errorf("print tree entity = %+v", added)
	}
	key := func(slot int64) reading.SlotKey { return reading.SlotKey{Owner: 90, Slot: slot} }
	// The rows: "deff" 9, "go" 10, blank 11, "end" 12: "end" starts at item 12 behind the number of the blank row.
	if rows := input.CodeStarts[key(12)]; len(rows) != 2 || rows[0].Number != "11" || rows[1].Number != "12" {
		t.Errorf("rows at end = %+v, want the blank one and its own", rows)
	}
	for slot, want := range map[int64]int64{1: 2, 6: 3, 12: 1} {
		if got := input.CodeIndents[key(slot)]; got != want {
			t.Errorf("row at %d starts with %d spaces, want %d", slot, got, want)
		}
	}
	if left := withoutCodeNumbers(records, input); len(left) != len(records)-7 {
		t.Errorf("%d of %d records left, want the numbers' 7 gone", len(left), len(records))
	}
}

// Numbers beside running text are declared, never set among its words.
func TestNumbersBesideTextAreDeclared(t *testing.T) {
	input, records := numberedBox([]string{"def f", "  go"})
	records[0]["style"] = map[string]any{"generic": "serif"}
	source := &Source{diagnostics: diagnostics.New(map[string]any{"codes": map[string]any{"text.line_numbers": map[string]any{"level": "warning"}}}, nil, false)}
	if _, err := source.bindNumberedCode(input, records, nil); err != nil {
		t.Fatal(err)
	}
	if input.CodeStarts != nil || input.FlowCandidates[0].Role != "paragraph" {
		t.Errorf("text was read as code: %+v", input.CodeStarts)
	}
	if left := withoutCodeNumbers(records, input); len(left) != len(records) {
		t.Errorf("%d of %d records left, want all", len(left), len(records))
	}
}
