package mathsource

import "testing"

// The body of a formula is looked for behind its delimiter: the a of \begin{math}a\end{math} is not the one of the name.
func TestBodyRangeIsBehindTheDelimiter(t *testing.T) {
	for source, want := range map[string][2]int{
		`é \begin{math}a\end{math}`:           {14, 15},
		`\begin {equation}  i \end{equation}`: {17, 21},
		`\(((\)`:                              {2, 4},
		`$a$`:                                 {1, 2},
		`$$b$$`:                               {2, 3},
	} {
		spans := NewSourceText(source, nil).Spans
		if len(spans) != 1 {
			t.Fatalf("%s: %d spans", source, len(spans))
		}
		if start, stop, ok := BodyRange(source, spans[0]); !ok || start != want[0] || stop != want[1] {
			t.Errorf("%s: %d-%d %v, want %v", source, start, stop, ok, want)
		}
	}
}
