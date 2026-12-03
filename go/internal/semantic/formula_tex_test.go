package semantic

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestMarkdownFormulaMath(t *testing.T) {
	writer := &markdown{}
	writer.export = &export{root: testRoot, w: writer, doc: paperdoc.FromMap(map[string]any{})}
	cases := []struct {
		field map[string]any
		want  string
		ok    bool
	}{
		{map[string]any{"text": "x_i+1"}, "x_i+1", true},
		{map[string]any{"text": "x & =1", "environment": "align*"}, "\\begin{aligned}\nx & =1\n\\end{aligned}", true},
		{map[string]any{"text": "x & =1 \\tag{3}", "environment": "align*"}, "", false},
		{map[string]any{"text": "\\text{a $b$}"}, "", false},
		{map[string]any{"text": "\\notacommand x"}, "", false},
	}
	for _, c := range cases {
		got, ok := writer.formulaMath(paperdoc.NodeFromMap(map[string]any{"formula_tex": c.field}))
		if got != c.want || ok != c.ok {
			t.Errorf("formulaMath(%v) = %q, %v; want %q, %v", c.field, got, ok, c.want, c.ok)
		}
	}
	if _, ok := writer.formulaMath(paperdoc.NodeFromMap(map[string]any{})); ok {
		t.Error("formulaMath without formula_tex")
	}
}
