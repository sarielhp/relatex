package tables

import (
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// Fixture geometry (tablefixture): columns 2_000_000 sp wide, rows 700_000 sp tall, the table at
// (1_000_000, 10_000_000).
const (
	jointLine   = 26_214.0
	jointColumn = 2_000_000.0
	jointLeft   = 1_000_000.0
	jointTop    = 10_000_000.0
	jointRow    = 700_000.0
)

// spannedGrid is tabularray's Table 2 of papers6/0290 in small: a cell spanning three rows in column
// 0, an hline under row 0 left out through the span, starting at start (sp left of column 1), and,
// when vline is set, the vertical rule tabularray paints inside column 0 at column 1's edge.
func spannedGrid(start float64, vline bool) map[string]any {
	rows := [][]tablefixture.Cell{{{Text: "A", Rowspan: 3}, {Text: "B"}}, {{Text: "C"}}, {{Text: "D"}}}
	grid := tablefixture.Grid(rows, nil)
	fragment := grid["native_fragments"].([]any)[0].(map[string]any)
	hline := map[string]any{"rect_sp": []any{jointLeft + jointColumn - start, jointTop + jointRow - jointLine/2, jointColumn + start, jointLine},
		"math": false, "in_row": false}
	rules := []any{hline}
	if vline {
		rules = append(rules, map[string]any{"rect_sp": []any{jointLeft + jointColumn - jointLine, jointTop, jointLine, 3 * jointRow},
			"math": false, "in_row": false})
	}
	fragment["rules"] = rules
	return grid
}

func layoutFailure(grid map[string]any) (string, bool) {
	root := filepath.Join("..", "..", "..", "..") // the schemas the grid is validated by
	return rescue(func() { checkGridLayout(root, decodeObject[RichGrid](grid)) })
}

// The hline's segment starting one vline width before the span's edge covers the vertical rule's
// joint, not the spanned cell: the table keeps its grid (papers6/0290 Tables 2, 4, 9, 13).
func TestHorizontalRuleOverAJointIsNoCrossing(t *testing.T) {
	if message, failed := layoutFailure(spannedGrid(jointLine, true)); failed {
		t.Fatalf("joint read as a crossing: %s", message)
	}
}

// Without the vertical rule there, or reaching further than its width, the segment crosses the span.
func TestHorizontalRuleIntoASpanStillCrosses(t *testing.T) {
	for name, grid := range map[string]map[string]any{
		"no vertical rule":    spannedGrid(jointLine, false),
		"twice the joint":     spannedGrid(2*jointLine, true),
		"one sp past a joint": spannedGrid(jointLine+3, true),
	} {
		if message, failed := layoutFailure(grid); !failed || message != "Native horizontal rule crosses a spanned cell interior" {
			t.Errorf("%s: failed %v, %q", name, failed, message)
		}
	}
}

// A vertical rule outside the last column (a table's right frame) touches the last cell's edge but
// adds nothing to a rule that reaches over it: coverage is judged within the table's columns.
func TestFrameOutsideTheColumnsIsNoJoint(t *testing.T) {
	rows := [][]tablefixture.Cell{{{Text: "A"}, {Text: "B"}}, {{Text: "C"}, {Text: "D"}}}
	grid := tablefixture.Grid(rows, nil)
	fragment := grid["native_fragments"].([]any)[0].(map[string]any)
	right := jointLeft + 2*jointColumn
	fragment["rules"] = []any{
		map[string]any{"rect_sp": []any{jointLeft, jointTop + jointRow - jointLine/2, 2*jointColumn + jointLine, jointLine}, "math": false, "in_row": false},
		map[string]any{"rect_sp": []any{right, jointTop, jointLine, 2 * jointRow}, "math": false, "in_row": false},
	}
	if message, failed := layoutFailure(grid); failed {
		t.Fatalf("frame counted as a joint: %s", message)
	}
}
