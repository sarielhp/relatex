package pipeline

import (
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/ojson"
)

// A two-column paper that the Typst export sets in one column (decision 211) and heads that it does not print are each
// reported once, with the writer's reason; an export without either, or a conversion without Typst, reports nothing.
func TestLayoutDiagnostics(t *testing.T) {
	profile := map[string]any{"codes": map[string]any{typstOneColumn: map[string]any{"level": "warning"}, typstHeadsLeftOut: map[string]any{"level": "warning"}}}
	narrowed := ojson.Object{{"typst-source", ojson.Object{{"one_column", ojson.Object{{"reason", "why"}}}}}}
	for _, trial := range []struct {
		results ojson.Object
		want    int
	}{
		{narrowed, 1},
		{ojson.Object{{"typst-source", ojson.Object{{"heads_left_out", ojson.Object{{"reason", "why"}}}}}}, 1},
		{ojson.Object{{"typst-source", ojson.Object{}}}, 0},
		{ojson.Object{}, 0},
	} {
		c := &conversion{diagnostics: diagnostics.New(profile, nil, false)}
		c.layoutDiagnostics(trial.results)
		entries := c.diagnostics.Entries()
		if len(entries) != trial.want {
			t.Errorf("%v: %d diagnostics, want %d", trial.results, len(entries), trial.want)
			continue
		}
		if trial.want == 1 && entries[0].(map[string]any)["message"] != "why" {
			t.Errorf("diagnostic = %v", entries[0])
		}
	}
}
