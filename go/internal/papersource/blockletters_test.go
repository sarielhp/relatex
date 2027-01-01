// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Words the record calls raised are so only when TeX printed them above the words beside them, or smaller.
func TestLowerWords(t *testing.T) {
	for name, test := range map[string]struct {
		base, size float64
		letters    int
		raised     bool
	}{
		"on the line":                {100, 10, 1, false},
		"above the line":             {96, 10, 1, true},
		"smaller":                    {100, 7, 1, true},
		"letters the print does not": {100, 10, 2, true},
	} {
		before, words, after, script := "ab", " [1]", " c", "super"
		content := []*paperdoc.Span{{Type: "text", Text: &before}, {Type: "text", Text: &words, Script: &script}, {Type: "text", Text: &after}}
		letters := []printedLetter{{page: 1, count: 2, base: 100, size: 10}}
		for range 3 {
			letters = append(letters, printedLetter{page: 1, count: test.letters, base: test.base, size: test.size})
		}
		lowerWords(content, append(letters, printedLetter{page: 1, count: 1, base: 112, size: 10}))
		if got := content[1].Script != nil; got != test.raised {
			t.Errorf("%s: raised %v", name, got)
		}
	}
}

// The mark of a note is raised, though the record does not call it a superscript: a superscript behind it is on its line and stays one
// (papers3/0632, the institute's number of an author with a \footnote).
func TestANumberBehindTheMarkOfANoteStaysRaised(t *testing.T) {
	name, mark, number, after, script := "Mirror", "∗", "1", ", Bob", "super"
	content := []*paperdoc.Span{{Type: "text", Text: &name}, {Type: "note_reference", Text: &mark}, {Type: "text", Text: &number, Script: &script}, {Type: "text", Text: &after}}
	letters := []printedLetter{{page: 1, count: 6, base: 100, size: 12}, {page: 1, count: 1, base: 95, size: 8}, {page: 1, count: 1, base: 95, size: 8},
		{page: 1, count: 4, base: 100, size: 12}}
	lowerWords(content, letters)
	if content[2].Script == nil {
		t.Error("the number of the institute stands on the line")
	}
}
