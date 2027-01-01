package typstfloats

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Lines set flush left share their left edge; centred lines, and one long paragraph with a short last line, do not.
func TestFlushLeft(t *testing.T) {
	for name, trial := range map[string]struct {
		lines []printedLine
		want  bool
	}{
		"a listing":           {[]printedLine{{88, 159}, {96, 160}, {96, 231}, {103, 185}, {88, 160}}, true},
		"a protruding quote":  {[]printedLine{{321, 505}, {319.5, 382}, {321, 357}, {321, 487}}, true},
		"centred lines":       {[]printedLine{{88, 212}, {100, 200}, {120, 180}, {95, 205}}, false},
		"a justified passage": {[]printedLine{{88, 300}, {88, 301}, {88, 299}, {88, 150}}, false},
		"nothing printed":     {nil, false},
	} {
		if got := flushLeft(trial.lines); got != trial.want {
			t.Errorf("%s: flushLeft = %v", name, got)
		}
	}
}

// Blank lines are no lines of the source; the rules at the end of a paragraph stand apart.
func TestSourceLinesAndTrailingRules(t *testing.T) {
	word := func(text string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &text} }
	breaks, rule := word(" "), &paperdoc.Span{Type: "rule"}
	breaks.LineBreak = true
	texts, rules := splitTrailingRules([]*paperdoc.Span{word("a"), breaks, breaks, {Type: "math"}, breaks, word(" "), rule})
	if len(rules) != 1 || len(texts) != 4 {
		t.Fatalf("texts %d, rules %d", len(texts), len(rules))
	}
	if lines := sourceLines(texts); len(lines) != 2 {
		t.Errorf("lines = %d, want 2", len(lines))
	}
}
