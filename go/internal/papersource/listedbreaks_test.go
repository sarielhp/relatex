package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// A list whose lines the author ends (\linebreak, the institutes of a collaboration) keeps its lines; a paragraph with one such line, and one
// whose lines begin at different places, stay as they are.
func TestALineOfAListEndsWhereTheAuthorEndsIt(t *testing.T) {
	columns := []reading.Extent{{Left: 100, Right: 400}}
	list := []reading.Extent{{Left: 100, Right: 220}, {Left: 100, Right: 250}, {Left: 100, Right: 398}, {Left: 100, Right: 180}, {Left: 100, Right: 230}}
	full := []reading.Extent{{Left: 100, Right: 400}, {Left: 100, Right: 220}, {Left: 100, Right: 399}, {Left: 100, Right: 400}, {Left: 100, Right: 230}}
	ragged := []reading.Extent{{Left: 100, Right: 220}, {Left: 100, Right: 250}, {Left: 140, Right: 260}, {Left: 100, Right: 180}, {Left: 100, Right: 230}}
	for name, test := range map[string]struct {
		lines []reading.Extent
		want  int
	}{"list": {list, 3}, "paragraph": {full, 0}, "ragged": {ragged, 0}} {
		words := []string{"Institute one,", "Institute two,", "Institute three and more,", "four,", "Institute five."}
		var texts []*wordsOfLine
		var text string
		for index, word := range words {
			line := &wordsOfLine{firstWord: test.lines[index].Left + 40}
			line.text.WriteString(letters(word))
			texts, text = append(texts, line), text+word+" "
		}
		node := &paperdoc.Node{Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
		breakListed(node, texts, test.lines, columns)
		breaks := 0
		for _, span := range node.Content {
			if span.LineBreak {
				breaks++
			}
		}
		if breaks != test.want {
			t.Errorf("%s: %d line ends, want %d", name, breaks, test.want)
		}
	}
}

// Each institute opens with its raised number: the one behind a full line does too, and the second line of a long one does not.
func TestAnInstituteBehindAFullLineOpensALine(t *testing.T) {
	lines := []reading.Extent{{Left: 100, Right: 220}, {Left: 100, Right: 250}, {Left: 100, Right: 398}, {Left: 100, Right: 180}, {Left: 100, Right: 399}, {Left: 100, Right: 150}}
	for _, test := range []struct {
		marks []bool
		want  []int
	}{
		{[]bool{true, true, true, true, true, false}, []int{1, 2, 3, 4}},
		{[]bool{true, true, false, true, true, false}, []int{1, 2, 4}},
	} {
		var texts []*wordsOfLine
		for at, mark := range test.marks {
			line := &wordsOfLine{firstWord: 140, mark: mark}
			line.text.WriteString("abcdef"[at : at+1])
			texts = append(texts, line)
		}
		if _, places := forcedBreaks(lines, texts, 300); !slices.Equal(places, test.want) {
			t.Errorf("the lines end behind %v letters, want %v", places, test.want)
		}
	}
}

// Two lines in letters of two sizes are two lines where the first ends early; a full first line runs on, as do lines of one size.
func TestALineOfAnotherSizeStaysByItself(t *testing.T) {
	columns := []reading.Extent{{Left: 100, Right: 500}}
	for name, test := range map[string]struct {
		right float64
		next  float64
		sizes [2]int64
		want  int
	}{
		"names and institute": {300, 100, [2]int64{12, 10}, 1},
		"a full first line":   {490, 100, [2]int64{12, 10}, 0},
		"one size":            {300, 100, [2]int64{10, 10}, 0},
		"no size known":       {300, 100, [2]int64{12, 0}, 0},
		"beside the first":    {180, 190, [2]int64{7, 10}, 0},
	} {
		var texts []*wordsOfLine
		for index, words := range []string{"NoraandMark", "InstituteofPhysics"} {
			line := &wordsOfLine{firstWord: 140, size: test.sizes[index]}
			line.text.WriteString(words)
			texts = append(texts, line)
		}
		node := &paperdoc.Node{Content: []*paperdoc.Span{{Type: "text", Text: new("Nora and Mark")}, {Type: "text", Text: new(" Institute of Physics")}}}
		breakResized(node, texts, []reading.Extent{{Left: 100, Right: test.right}, {Left: test.next, Right: 250}}, columns)
		if breaks := len(node.Content) - 2; breaks != test.want {
			t.Errorf("%s: %d line ends, want %d", name, breaks, test.want)
		}
		if last := *node.Content[len(node.Content)-1].Text; (last == "Institute of Physics") != (test.want == 1) {
			t.Errorf("%s: the last words are %q", name, last)
		}
	}
}
