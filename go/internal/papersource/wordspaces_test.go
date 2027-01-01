package papersource

// suite: unit

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestTheSpaceBeforeATypewriterWordIsNotOne(t *testing.T) {
	serif, mono := "serif", "monospace"
	words, code := &paperdoc.Style{Generic: &serif}, &paperdoc.Style{Generic: &mono}
	text := func(own string, style *paperdoc.Style) *paperdoc.Span {
		return &paperdoc.Span{Type: "text", Text: &own, Style: style}
	}
	content := []*paperdoc.Span{text("use", words), text(" vmclear", code), text(" or", code), text(" with", words), {Type: "math"}, text(" x", code), text("  y", code)}
	got := ""
	for _, span := range spacedWords(content) {
		if span.Text != nil {
			got += *span.Text
		}
		got += "|"
	}
	if want := "use |vmclear| or| with|| |x|  y|"; got != want {
		t.Errorf("%q, not %q", got, want)
	}
}
