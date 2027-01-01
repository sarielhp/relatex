package typstfloats

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A caption stands on the side of the float's table or image that its source has it on; stray text decides only without either.
func TestTheSideOfACaption(t *testing.T) {
	words, blank := "ccccc", " "
	part := func(spans ...*paperdoc.Span) *paperdoc.Node {
		return &paperdoc.Node{ID: "p", Type: "paragraph", Content: spans}
	}
	caption := &paperdoc.Node{ID: "c", Type: "float_caption"}
	text, table := part(&paperdoc.Span{Type: "text", Text: &words}), part(&paperdoc.Span{Type: "table_grid"})
	empty, rule := part(&paperdoc.Span{Type: "text", Text: &blank}), part(&paperdoc.Span{Type: "rule"})
	code := &paperdoc.Node{ID: "l", Type: "code"}
	for _, test := range []struct {
		name  string
		parts []*paperdoc.Node
		above bool
	}{
		{"before the table", []*paperdoc.Node{caption, table}, true},
		{"after the table", []*paperdoc.Node{table, caption}, false},
		{"after a stray word, before the table", []*paperdoc.Node{text, caption, table}, true},
		{"after the table, before a note", []*paperdoc.Node{table, caption, text}, false},
		{"after a stray word, before a listing", []*paperdoc.Node{text, caption, code}, true},
		{"after a float of text", []*paperdoc.Node{text, caption}, false},
		{"before a float of text", []*paperdoc.Node{caption, text}, true},
		{"after a rule and a blank", []*paperdoc.Node{rule, empty, caption, text}, true},
		{"alone", []*paperdoc.Node{rule, caption}, false},
	} {
		if got := captionAbove(test.parts, "c"); got != test.above {
			t.Errorf("%s: above %t, want %t", test.name, got, test.above)
		}
	}
}
