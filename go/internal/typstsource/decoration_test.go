package typstsource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A decorated run keeps its line (decision 134): text-mode \underline and soul's \ul are
// #underline[], soul's \st is #strike[].
func TestStyledDecoratesUnderlinedAndStruckRuns(t *testing.T) {
	e := &exporter{}
	cases := map[string]string{"underline": "#underline[word]", "strike": "#strike[word]", "": "word"}
	word := "word"
	for decoration, want := range cases {
		span := &paperdoc.Span{Type: "text", Text: &word}
		if decoration != "" {
			dec := decoration
			span.Decoration = &dec
		}
		if got := e.styled("word", styleOf(span, false), ""); got != want {
			t.Errorf("%q: styled = %s, want %s", decoration, got, want)
		}
	}
}
