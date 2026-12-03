package tablemodel

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// spannedLayout is tabularray's Table 2 of papers6/0290 in small: a cell spanning three rows in
// column 0, an hline under row 0 left out through the span and starting start sp left of column 1,
// and, when vline is set, the vertical rule tabularray paints inside column 0 at column 1's edge.
func spannedLayout(t *testing.T, start float64, vline bool) string {
	t.Helper()
	rows := [][]tablefixture.Cell{{{Text: "A", Rowspan: 3}, {Text: "B"}}, {{Text: "C"}}, {{Text: "D"}}}
	grid := tablefixture.Grid(rows, nil)
	fragment := grid["native_fragments"].([]any)[0].(map[string]any)
	edge, top, width, height := 3_000_000.0, 10_000_000.0, float64(line), 700_000.0
	rules := []any{map[string]any{"rect_sp": []any{edge - start, top + height - width/2, 2_000_000.0 + start, line}, "math": false, "in_row": false}}
	if vline {
		rules = append(rules, map[string]any{"rect_sp": []any{edge - width, top, line, 3 * int64(height)}, "math": false, "in_row": false})
	}
	fragment["rules"] = rules
	model, _, err := ReadTable(filepath.Join("..", "..", ".."), grid, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewLayout(model)
	if err == nil {
		return ""
	}
	var failure stagefail.Failure
	ok := errors.As(err, &failure)
	if !ok {
		t.Fatalf("layout error %T: %v", err, err)
	}
	return failure.Message
}

// The segment starting one vline width before the span's edge covers the vertical rule's joint, not
// the spanned cell; one reaching further, or with no vertical rule there, still crosses it.
func TestHorizontalRuleJointAtASpan(t *testing.T) {
	if failure := spannedLayout(t, float64(line), true); failure != "" {
		t.Fatalf("joint read as a crossing: %s", failure)
	}
	crossing := "Native horizontal rule crosses a spanned cell interior"
	for name, failure := range map[string]string{
		"no vertical rule":    spannedLayout(t, float64(line), false),
		"twice the joint":     spannedLayout(t, float64(2*line), true),
		"one sp past a joint": spannedLayout(t, float64(line)+3, true),
	} {
		if failure != crossing {
			t.Errorf("%s: %q", name, failure)
		}
	}
}
