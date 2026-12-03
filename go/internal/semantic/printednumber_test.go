package semantic

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The heading-number switch in Markdown: a number the collector saw the heading print is separated from the title the
// reading glued to it ("1)Introduction"); an observed unnumbered heading keeps its text ("3D models" from
// \section*{3D models}), and so does a number ending in a letter ("A" before "Appendix"). Without a printed number
// the legacy expression separates digits only, "3D models" included.
func TestSeparatedNumber(t *testing.T) {
	heading := func(printed any) *paperdoc.Node {
		semantics := map[string]any{"kind": "heading"}
		if printed != nil {
			semantics["printed_number"] = printed
		}
		return paperdoc.NodeFromMap(map[string]any{"type": "heading", "semantics": semantics})
	}
	for _, test := range []struct {
		printed     any
		body, want  string
		description string
	}{
		{"2.1", "2.1Results", "2.1 Results", "a glued number"},
		{"2", "2.Results", "2. Results", "a glued number and its period"},
		{"1)", "1)Introduction", "1) Introduction", "a form the legacy expression does not read"},
		{"2.1", "2.1 Results", "2.1 Results", "a separated number"},
		{"", "3D models", "3D models", "an observed unnumbered heading"},
		{"A", "Appendix", "Appendix", "a lettered number"},
		{nil, "2.1Results", "2.1 Results", "legacy"},
		{nil, "3D models", "3 D models", "legacy, the digits of an unnumbered title"},
	} {
		if got := separatedNumber(heading(test.printed), test.body); got != test.want {
			t.Errorf("%s: %q, want %q", test.description, got, test.want)
		}
	}
}
