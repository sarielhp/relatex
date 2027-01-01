package pipeline

import (
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// printedPages is a one-row grid whose row is recorded once on each of the pages.
func printedPages(cell tablefixture.Cell, pages ...int64) map[string]any {
	grid := tablefixture.Grid([][]tablefixture.Cell{{cell}}, nil)
	rows := grid["native_fragments"].([]any)[0].(map[string]any)["rows"]
	fragments := []any{}
	for _, page := range pages {
		fragments = append(fragments, map[string]any{"page": page, "rows": rows, "rules": []any{}})
	}
	grid["native_fragments"] = fragments
	return grid
}

func TestNestedTableWithoutOneRecordPerPrintIsDeclared(t *testing.T) {
	profile, err := diagnostics.LoadProfile("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		pages []int64
		want  any
	}{{[]int64{1, 2}, nil}, {[]int64{1, 3}, int64(1)}} {
		inner := map[string]any{"type": "table_grid", "id": "inner", "grid": printedPages(tablefixture.Cell{Text: "Inner"}, test.pages...)}
		outer := printedPages(tablefixture.Cell{Text: "Head"}, 1, 2)
		outer["cells"].([]any)[0].(map[string]any)["content"] = []any{inner}
		node := map[string]any{"content": []any{map[string]any{"type": "table_grid", "id": "outer", "grid": outer}}}
		c := &conversion{diagnostics: diagnostics.New(profile, nil, false),
			document: map[string]any{"nodes": map[string]any{"n-1": node}, "block_order": []any{"n-1"}}}
		c.options.Root = "../../.."
		c.nestedPrintDiagnostics()
		if got := c.diagnosticCodes().Get("table.nested_print_omitted"); got != test.want {
			t.Errorf("pages %v: %v diagnostics, want %v", test.pages, got, test.want)
		}
	}
}
