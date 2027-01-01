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
		{map[string]any{"text": "a &=& b", "environment": "eqnarray*"}, "\\begin{aligned}\na &= b\n\\end{aligned}", true},
		{map[string]any{"text": "&&+c", "environment": "eqnarray"}, "\\begin{aligned}\n&+c\n\\end{aligned}", true},
		{map[string]any{"text": "\\text{a & b} &=& c", "environment": "eqnarray*"}, "\\begin{aligned}\n\\text{a & b} &= c\n\\end{aligned}", true},
		{map[string]any{"text": "\\lefteqn{x} &=& y", "environment": "eqnarray*"}, "", false},
		{map[string]any{"text": "a &= b", "environment": "eqnarray*"}, "", false},
		{map[string]any{"text": "a &=& b &=& c", "environment": "eqnarray*"}, "", false},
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

func TestEqnarrayColumns(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"a &=& b", "a &= b", true},
		{"&&+c", "&+c", true},
		{"x & = & 1", "x & =  1", true},
		{"a &=& b \\\\ c &=& d", "a &= b \\\\ c &= d", true},
		{"\\text{a & b} &=& c", "\\text{a & b} &= c", true},
		{"a \\& b &=& c", "a \\& b &= c", true},
		{"\\lefteqn{x} &=& y", "", false},
		{"a &= b", "", false},
		{"a &=& b &=& c", "", false},
	}
	for _, tc := range cases {
		got, ok := eqnarrayColumns(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("eqnarrayColumns(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}
