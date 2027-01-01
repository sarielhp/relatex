package typstinline

import (
	"testing"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// A paragraph ending in a line break must not end in `\]` (an escaped bracket) once the
// writer closes its content block (books/0003 chapter 6, the algorithm figure).
func TestTrimTrailingBreak(t *testing.T) {
	cases := map[string]string{
		`a \ b \`: `a \ b`,
		`a \ \`:   `a`,
		`a\\`:     `a\\`,
		`plain`:   `plain`,
	}
	for in, want := range cases {
		if got := trimTrailingBreak(in); got != want {
			t.Errorf("trimTrailingBreak(%q) = %q, want %q", in, got, want)
		}
	}
}

// Inline text ending in a line break (a heading, theorem or bibliography item ending in \\, papers/0173,
// papers3/0528, papers6/0284) drops it: the content block's closing bracket must not read as escaped.
func TestDropTrailingBreaks(t *testing.T) {
	cases := map[string]string{
		`it holds that \`: `it holds that`,
		"a \\ \n":         `a`,
		`a \ b`:           `a \ b`,
		`a\\`:             `a\\`,
		`a \\`:            `a \\`,
		`\`:               ``,
	}
	for in, want := range cases {
		if got := strtext.DropTrailingBreaks(in); got != want {
			t.Errorf("strtext.DropTrailingBreaks(%q) = %q, want %q", in, got, want)
		}
	}
}
