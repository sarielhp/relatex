package pagetext

import (
	"strings"
	"testing"
)

// The large first letter of a paragraph is printed apart from its word, S ocial; the page draws it in front of the same word (papers5/1187).
func TestAWordBehindItsLargeFirstLetter(t *testing.T) {
	const sentence = "Social behavior is defined as the interactions among individuals of a species"
	paper := func(size float64) []PrintedWord {
		words := printed("S ocial" + strings.TrimPrefix(sentence, "Social"))
		for index := range words {
			words[index].Points = 10
		}
		words[0].Points = size
		return words
	}
	page := func(initial string) Page {
		drawn := shown(sentence)
		drawn.Words[0].Initial = initial
		return drawn
	}
	if found := Compare(Print{Words: paper(28)}, page("S")); len(found) != 0 {
		t.Errorf("behind its first letter: %+v", found)
	}
	for name, found := range map[string][]Result{
		"a letter of the size of the text": Compare(Print{Words: paper(10)}, page("S")),
		"no drawn letter":                  Compare(Print{Words: paper(28)}, page("")),
		"another letter":                   Compare(Print{Words: paper(28)}, page("T")),
	} {
		if kinds(found) != "spacing" {
			t.Errorf("%s: %+v", name, found)
		}
	}
}
