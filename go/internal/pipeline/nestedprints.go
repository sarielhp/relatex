package pipeline

import (
	"fmt"
	"strings"

	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// nestedPrintDiagnostics declares each table nested in a repeated row that is written in the
// row's first print alone (tablemodel.RowPrint.Of), with the text the later prints leave out.
func (c *conversion) nestedPrintDiagnostics() {
	nodes, _ := c.document["nodes"].(map[string]any)
	order, _ := c.document["block_order"].([]any)
	declared := map[string]bool{}
	visit := func(span map[string]any, _ bool, at tablemodel.RowPrint) {
		id, _ := span["id"].(string)
		if span["type"] != "table_grid" || !at.Once || at.Index != 0 || len(at.Pages) < 2 || declared[id] {
			return
		}
		declared[id] = true
		c.diagnostics.Add("table.nested_print_omitted", fmt.Sprintf("a table nested in a repeated row (table %s) is written "+
			"in the row's first print alone; the %d later prints leave out its text «%s»", id, len(at.Pages)-1,
			strings.Join(tableTexts(span), " ")), nil)
	}
	for _, key := range order {
		name, _ := key.(string)
		node, _ := nodes[name].(map[string]any)
		content, _ := node["content"].([]any)
		for _, value := range content {
			// Only a table with a grid can hold another.
			span, _ := value.(map[string]any)
			if _, ok := span["grid"].(map[string]any); ok {
				inline.WalkShown(c.options.Root, []any{value}, visit)
			}
		}
	}
}

// tableTexts are the printed texts of a table's spans, its cells in row and column order.
func tableTexts(table map[string]any) []string {
	texts := []string{}
	for _, span := range inline.Deep([]any{table}) {
		if text, ok := span["text"].(string); ok && strings.TrimSpace(text) != "" {
			texts = append(texts, strings.TrimSpace(text))
		}
	}
	return texts
}
