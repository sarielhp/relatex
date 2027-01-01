package papersource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// wordLine is a line of letters 5 bp wide from left on, and its spots.
func wordLine(text string, left, base float64) []letterSpot {
	var spots []letterSpot
	for _, char := range text {
		if char != ' ' {
			spots = append(spots, letterSpot{1, left, left + 5, base, 1})
		}
		left += 5
	}
	return spots
}

func spanSigns(content []*paperdoc.Span) string {
	var parts []string
	for _, span := range content {
		switch {
		case span.Type == "rule" && *span.WidthSP > *span.HeightSP:
			parts = append(parts, "-")
		case span.Type == "rule":
			parts = append(parts, "|")
		case span.Type == "math":
			parts = append(parts, "$")
		default:
			parts = append(parts, *span.Text)
		}
	}
	return strings.Join(parts, "/")
}

func TestTheRulesOfAFramedWordGoAroundIt(t *testing.T) {
	across, upright := frameRules(36, 14)
	text := func(words string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &words} }
	formula := &paperdoc.Span{Type: "math"}
	frameFrom := func(left float64) map[int][]pdfHorizRule {
		return map[int][]pdfHorizRule{1: {{left: left, right: left + 36, top: 90, bottom: 90.4}}}
	}
	for _, test := range []struct {
		name    string
		before  []*paperdoc.Span
		letters []letterSpot
		frame   float64
		want    string
	}{
		{"the last word", []*paperdoc.Span{text("a framed")}, wordLine("a framed in", 100, 100), 107, "a /-/|/framed/|/-/ in"},
		{"a word of its own span", []*paperdoc.Span{text("a "), text("framed")}, wordLine("a framed in", 100, 100), 107, "a /-/|/framed/|/-/ in"},
		{"a formula", []*paperdoc.Span{text("a "), formula, text(" ")}, append(wordLine("a", 100, 100), wordLine("in", 145, 100)...), 107, "a /-/|/$/ /|/-/ in"},
		{"no such frame in print", []*paperdoc.Span{text("a framed")}, wordLine("a framed in", 100, 100), 300, "a framed/-/|/|/-/ in"},
		{"letters counted differently", []*paperdoc.Span{text("a framed")}, wordLine("a frame in", 100, 100), 107, "a framed/-/|/|/-/ in"},
	} {
		node := &paperdoc.Node{Type: "paragraph", Content: append(test.before, across, upright, upright, across, text(" in"))}
		surroundWords(node, test.letters, frameFrom(test.frame))
		if got := spanSigns(node.Content); got != test.want {
			t.Errorf("%s: %q, not %q", test.name, got, test.want)
		}
	}
}
