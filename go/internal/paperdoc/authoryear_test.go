package paperdoc

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"path/filepath"
	"strings"
	"testing"
)

// authorYearGraph: a citation "Aasi 2001" of entry 1, and two entries in blocks e1 and e2 (the
// second also holding words of entry 1 when owner2 is 1) with the given numbers; the link records linkNumber.
func authorYearGraph(numbers [2]string, linkNumber string, owner2 int64) (map[string]any, map[string]any, []any) {
	text := func(value string, fields map[string]any) any {
		return mergeMap(map[string]any{"type": "text", "text": value}, fields)
	}
	nodes := map[string]any{
		"p":  map[string]any{"id": "p", "content": []any{text("Aasi 2001", map[string]any{"citation": int64(1), "citation_link": int64(1)})}},
		"e1": map[string]any{"id": "e1", "content": []any{text("Aasi, J. (2001).", map[string]any{"bibliography_entry": int64(1)})}},
		"e2": map[string]any{"id": "e2", "content": []any{text("Abbott, B. (2002).", map[string]any{"bibliography_entry": int64(2)})}},
	}
	blocks1 := []any{"e1"}
	if owner2 == 1 { // entry 1 also owns words of e2
		e2 := nodes["e2"].(map[string]any)
		e2["content"] = append(e2["content"].([]any), text(" 2001b.", map[string]any{"bibliography_entry": int64(1)}))
		blocks1 = []any{"e1", "e2"}
	}
	graph := map[string]any{"status": "projected", "qualified": false,
		"entries": []any{
			map[string]any{"id": int64(1), "key": "a", "number": numbers[0], "blocks": blocks1},
			map[string]any{"id": int64(2), "key": "b", "number": numbers[1], "blocks": []any{"e2"}},
		},
		"calls": []any{map[string]any{"id": int64(1), "keys": []any{"a"}, "targets": []any{int64(1)}}},
		"links": []any{map[string]any{"id": int64(1), "citation": int64(1), "key": "a", "number": linkNumber, "entry": int64(1)}}}
	return graph, nodes, []any{"p", "e1", "e2"}
}

// validateAuthorYear is ValidateCitations' refusal, "" when it accepts the graph.
func validateAuthorYear(numbers [2]string, linkNumber string, owner2 int64) (message string) {
	root := filepath.Join("..", "..", "..")
	defer func() {
		if failure, ok := recover().(stagefail.Failure); ok {
			message = failure.Message
		}
	}()
	graph, nodes, order := authorYearGraph(numbers, linkNumber, owner2)
	ValidateCitations(graph, nodes, order, root)
	return ""
}

// An author-year list prints no labels, so its entries' numbers are empty (decision 196, citations
// rule 2; papers3:0599, papers5:1192) and so are their links'; a numbered list still holds labels.
func TestAnAuthorYearEntryHoldsNoNumber(t *testing.T) {
	if message := validateAuthorYear([2]string{"", ""}, "", 2); message != "" {
		t.Fatalf("author-year graph refused: %s", message)
	}
	if message := validateAuthorYear([2]string{"1", "2"}, "1", 2); message != "" {
		t.Fatalf("numbered graph refused: %s", message)
	}
}

// The empty number is no hole in the validation: a link still carries its entry's number, a
// number is still a label, and an unlabelled item's block holds no other entry (two unlabelled
// entries sharing a block are not a merged REVTeX item, which shares its item's printed label).
func TestAnEmptyNumberKeepsTheGraphChecked(t *testing.T) {
	cases := []struct {
		numbers    [2]string
		link       string
		owner      int64
		refusalHas string
	}{
		{[2]string{"", ""}, "1", 2, "hyperlink target mismatch"},
		{[2]string{"1", "2"}, "", 2, "hyperlink target mismatch"},
		{[2]string{"", "[2]"}, "", 2, "Invalid paper bibliography number"},
		{[2]string{"", ""}, "", 1, "Mixed bibliography block ownership"},
	}
	for _, test := range cases {
		if message := validateAuthorYear(test.numbers, test.link, test.owner); !strings.Contains(message, test.refusalHas) {
			t.Errorf("numbers %v link %q owner %d: refusal %q, want %q", test.numbers, test.link, test.owner, message, test.refusalHas)
		}
	}
}
