package blocks

import "testing"

func TestJoinCells(t *testing.T) {
	for _, check := range []struct {
		name   string
		row    []string
		before int
		want   string
	}{
		{"cells of one line", []string{"a", "= b"}, 2, "a & = b"},
		{"a further line in its cell's column", []string{"a", "= b \\\n  + c"}, 0, "a & = b \\\n  & + c"},
		{"beside a number at the left", []string{"a", "= b \\\n  + c"}, 2, "a & = b \\\n  & & & + c"},
		{"the first cell", []string{"a \\\n  b", "= c"}, 0, "a \\\n  b & = c"},
		{"a break inside brackets", []string{"a", "attach(b \\\n  c, t: 2)"}, 0, "a & attach(b \\\n  c, t: 2)"},
		{"a bracket in a string", []string{"a", "\"(\" b \\\n  c"}, 0, "a & \"(\" b \\\n  & c"},
		{"an escaped bracket", []string{"a", "\\( b \\\n  c"}, 0, "a & \\( b \\\n  & c"},
	} {
		if got := joinCells(check.row, check.before); got != check.want {
			t.Errorf("%s: %q, want %q", check.name, got, check.want)
		}
	}
}
