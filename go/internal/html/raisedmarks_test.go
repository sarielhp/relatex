package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestTheTextBeforeAMark(t *testing.T) {
	word, math := func(text string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &text} }, &paperdoc.Span{Type: "math"}
	if text, ok := textBefore([]*paperdoc.Span{word("Ming"), word(" Li"), math}, 2); !ok || !strings.HasSuffix(text, "Ming Li") {
		t.Errorf("%q %v", text, ok)
	}
	if _, ok := textBefore([]*paperdoc.Span{word("a "), math, math}, 2); ok {
		t.Error("a script behind a formula is its power")
	}
	if text, ok := textBefore([]*paperdoc.Span{{Type: "reference"}, math}, 1); !ok || text != " " {
		t.Errorf("%q %v", text, ok)
	}
}
