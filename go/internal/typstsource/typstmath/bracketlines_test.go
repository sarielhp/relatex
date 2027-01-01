package typstmath

import "testing"

func TestBracketsOverLinesWithAPower(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  string
	}{
		{"a power after the pair (papers3/0602)", []string{"f & = sum_k ( a", "& quad + b )^2 z"},
			"f & = sum_k lr(\\( a ) \\\n  & lr( quad + b \\) )^2 z"},
		{"an index after the inner pair", []string{"& ( a + [ x", "& y ]_k ) z"},
			"& lr(\\( a + lr(\\[ x )  ) \\\n  & lr( lr( y \\] )_k \\) ) z"},
		{"the display writer's quoted bracket", []string{`& "[" x`, `& y "]"^2`},
			"& lr(\\[ x ) \\\n  & lr( y \\] )^2"},
		{"a pair in two lines without a power stays", []string{"& ( a", "& b ) z"}, "& ( a \\\n  & b ) z"},
		{"pairs within their lines stay", []string{"& ( a )^2", "& ( b )_k"}, "& ( a )^2 \\\n  & ( b )_k"},
		{"a bracket that is never closed stays", []string{"& ( a", "& b"}, "& ( a \\\n  & b"},
		{"a quoted word holds no bracket", []string{`& "(" a`, `& ")"^2`}, "& \"(\" a \\\n  & \")\"^2"},
	}
	for _, test := range cases {
		if got := JoinLines(test.lines); got != test.want {
			t.Errorf("%s:\n got %q\nwant %q", test.name, got, test.want)
		}
	}
}

// A comma in a group is an argument's end to Typst, unless a pair of its own holds it.
func TestCommasBesideALoneBracket(t *testing.T) {
	got := JoinLines([]string{"a, & ( b, frac(c, d)", "& e; f )^2, g"})
	want := "a, & lr(\\( b\\, frac(c, d) ) \\\n  & lr( e\\; f \\) )^2, g"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// Words that end with a backslash end at the quote after it: the comma behind them is no argument's end.
func TestCommaBehindABackslash(t *testing.T) {
	if got, want := argument(`"C:\\" , x`), `"C:\\" \, x`; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got, want := argument(`"a \" , b" , x`), `"a \" , b" \, x`; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
