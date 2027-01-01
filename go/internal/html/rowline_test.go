package html

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A row with a formula alone beside words names the font of its words, the largest of them; a row of one font does not.
func TestARowOfWordsAndFormulasNamesTheFontOfItsWords(t *testing.T) {
	word := func(text string, size int64, generic string) *paperdoc.Span {
		return &paperdoc.Span{Type: "text", Text: &text, Style: &paperdoc.Style{SizeSP: &size, Generic: &generic, Source: new("nfss-font-id"), FontName: new("f"),
			Encoding: new("T1"), Family: new("ptm"), Series: new("m"), Shape: new("n"), FontID: new(int64(1))}}
	}
	formula := &paperdoc.Span{Type: "math", Node: new("m")}
	typed := map[string]*paperdoc.Cell{
		"words": {Content: []*paperdoc.Span{word("Number", 655_360, "serif")}}, "formula": {Content: []*paperdoc.Span{formula}},
		"small": {Content: []*paperdoc.Span{word("a long remark", 589_824, "sans-serif")}}, "empty": {},
	}
	p := &Paper{doc: &paperdoc.Document{Nodes: map[string]*paperdoc.Node{}}, base: 655_360}
	for _, test := range []struct {
		cells []string
		want  string
	}{
		{[]string{"words", "formula"}, ";--line:1.000000rem serif"}, {[]string{"small", "words"}, ";--line:1.000000rem serif"},
		{[]string{"formula", "small"}, ";--line:0.900000rem sans-serif"}, {[]string{"words", "words", "empty"}, ""}, {[]string{"formula", "formula"}, ""},
	} {
		var row []*tablemodel.Cell
		for _, id := range test.cells {
			row = append(row, &tablemodel.Cell{ID: id})
		}
		if got := p.rowLine(row, typed); got != test.want {
			t.Errorf("%v: %q, want %q", test.cells, got, test.want)
		}
	}
	p.pixelTables = true
	if got := p.rowLine([]*tablemodel.Cell{{ID: "words"}, {ID: "formula"}}, typed); got != "" {
		t.Errorf("a table of Markdown has %q", got)
	}
}
