package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// Three boxes of centred lines, two beside each other and one below: the letters at which the first two end.
func TestBoxesOfAuthorsEndWhereTheNextStands(t *testing.T) {
	said := func(words ...string) (texts []*wordsOfLine) {
		for _, word := range words {
			line := &wordsOfLine{}
			line.text.WriteString(word)
			texts = append(texts, line)
		}
		return texts
	}
	lines := []reading.Extent{{Left: 100, Right: 200}, {Left: 120, Right: 180}, {Left: 300, Right: 400}, {Left: 320, Right: 380}, {Left: 200, Right: 300}, {Left: 210, Right: 290}}
	places := []linePlace{{1, 10}, {1, 20}, {1, 10}, {1, 20}, {1, 40}, {1, 50}}
	texts := said("Ann", "Uni", "Bob", "Lab", "Eve", "Home")
	if got := boxEnds(lines, places, texts); !slices.Equal(got, []int{6, 12}) {
		t.Errorf("ends %v", got)
	}
	if got := boxEnds(lines[:2], places[:2], texts[:2]); got != nil {
		t.Errorf("one box: %v", got)
	}
	below := []linePlace{{1, 10}, {1, 20}, {1, 40}, {1, 50}}
	if got := boxEnds(lines[:4], below, texts[:4]); !slices.Equal(got, []int{6}) {
		t.Errorf("one below the other: %v", got)
	}
	ragged := []reading.Extent{{Left: 100, Right: 200}, {Left: 100, Right: 180}, {Left: 100, Right: 180}, {Left: 100, Right: 150}}
	if got := boxEnds(ragged, below, texts[:4]); got != nil {
		t.Errorf("a paragraph: %v", got)
	}
	overColumns := []reading.Extent{{Left: 110, Right: 300}, {Left: 100, Right: 300}, {Left: 320, Right: 520}, {Left: 320, Right: 510}}
	if got := boxEnds(overColumns, places[:4], texts[:4]); got != nil {
		t.Errorf("a paragraph over two columns: %v", got)
	}
	places[2].page = 2
	if got := boxEnds(lines, places, texts); got != nil {
		t.Errorf("lines of two pages: %v", got)
	}
	words := func(text string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &text} }
	boxed := endBoxes([]*paperdoc.Span{words("Ann"), lineEndSpan(), words("Uni Bob"), lineEndSpan(), words("Lab"), lineEndSpan(), words("Eve")}, []int{6, 12})
	var ends []int
	for at, span := range boxed {
		if span.BoxEnd {
			ends = append(ends, at)
		}
	}
	if !slices.Equal(ends, []int{3, 7}) || contentText(boxed) != "AnnUniBobLabEve" {
		t.Errorf("ends at %v of %q", ends, contentText(boxed))
	}
}
