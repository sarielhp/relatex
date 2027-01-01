package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// The labels under two pictures stood beside the second one, (a), and under it, (b) (papers5/1553).
func TestLabelsUnderPicturesAreOneLineBelowThem(t *testing.T) {
	columns := []reading.Extent{{Left: 100, Right: 500}}
	for name, test := range map[string]struct {
		left  float64
		paged bool
		under bool
		want  string
	}{
		"under them":            {190, false, true, "II/(a) (b)"},
		"in pages of their own": {190, true, true, "II/(a)(b)"},
		"beside the last":       {300, false, false, "II (a) (b)"},
	} {
		picture := func(id string) *paperdoc.Span {
			return &paperdoc.Span{Type: "image", ID: new(id), WidthSP: new(int64(190 * 65781)), HeightSP: new(int64(65536))}
		}
		node := &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{picture("1"), {Type: "text", Text: new(" ")}, picture("2"),
			{Type: "text", Text: new(" (a)")}, {Type: "text", Text: new(" (b)")}}}
		if test.paged {
			node.Content = append(node.Content[:4:4], &paperdoc.Span{Type: "text", Text: new(" "), LineBreak: true}, &paperdoc.Span{Type: "text", Text: new("(b)")})
		}
		var texts []*wordsOfLine
		for _, words := range []string{"(a)", "(b)"} {
			line := &wordsOfLine{}
			line.text.WriteString(words)
			texts = append(texts, line)
		}
		lines := []reading.Extent{{Left: test.left, Right: test.left + 12}, {Left: test.left + 100, Right: test.left + 112}}
		under := labelsUnderPictures(node, texts, lines, columns)
		got := ""
		for _, span := range node.Content {
			switch {
			case span.Type == "image":
				got += "I"
			case span.LineBreak:
				got += "/"
			case *span.Text != " ":
				got += *span.Text
			}
		}
		if under != test.under || got != test.want {
			t.Errorf("%s: %v, %q, want %q", name, under, got, test.want)
		}
	}
}
