// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// The institutes of a collaboration end line by line; the lines of an abstract narrower than the page do not.
func TestBreakListed(t *testing.T) {
	columns := []reading.Extent{{Left: 54, Right: 562}}
	for name, test := range map[string]struct {
		rights []float64
		want   int
	}{
		"institutes": {[]float64{300, 420, 380, 350, 200}, 4},
		"abstract":   {[]float64{440, 440, 440, 440, 200}, 0},
		"ragged":     {[]float64{420, 440, 425, 410, 200}, 0},
	} {
		text := "abcde"
		node := &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
		var lines []reading.Extent
		var texts []*wordsOfLine
		for at, right := range test.rights {
			lines = append(lines, reading.Extent{Left: 54, Right: right})
			line := &wordsOfLine{firstWord: 90}
			line.text.WriteString(text[at : at+1])
			texts = append(texts, line)
		}
		breakListed(node, texts, lines, columns)
		ends := 0
		for _, span := range node.Content {
			if span.LineBreak {
				ends++
			}
		}
		if ends != test.want {
			t.Errorf("%s: %d line ends, want %d", name, ends, test.want)
		}
	}
}
