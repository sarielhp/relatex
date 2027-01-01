package pagetext

import (
	"strings"
	"testing"
)

// Planted faults of the words' comparison: the printed words, and a page that shows them or not.

func printed(text string) []PrintedWord {
	var found []PrintedWord
	for index, word := range strings.Fields(text) {
		found = append(found, PrintedWord{Text: word, Page: 1, X: float64(index), Y: 10})
	}
	return found
}

func shown(text string) Page {
	var page Page
	for _, word := range strings.Fields(text) {
		page.Words = append(page.Words, Word{Text: word})
	}
	return page
}

func kinds(found []Result) string {
	var all []string
	for _, one := range found {
		all = append(all, one.Kind)
	}
	return strings.Join(all, " ")
}

const sentence = "the quick brown fox jumps over the lazy dog and runs into the deep wood"

func TestPlantedFaultsOfWords(t *testing.T) {
	for name, one := range map[string]struct{ page, kinds string }{
		"as printed":   {sentence, ""},
		"a lost word":  {strings.Replace(sentence, "brown ", "", 1), "lost"},
		"an added one": {strings.Replace(sentence, "fox", "red fox", 1), "added"},
		"run together": {strings.Replace(sentence, "lazy dog", "lazydog", 1), "spacing"},
		"out of order": {strings.Replace(sentence, "the quick brown fox ", "", 1) + " the quick brown fox", "order"},
	} {
		if got := kinds(Compare(Print{Words: printed(sentence)}, shown(one.page))); got != one.kinds {
			t.Errorf("%s: kinds %q, want %q", name, got, one.kinds)
		}
	}
}

func TestAWordThatCannotBeSeen(t *testing.T) {
	page := shown(sentence)
	page.Words[2].Hidden = true
	if got := kinds(Compare(Print{Words: printed(sentence)}, page)); got != "hidden" {
		t.Errorf("kinds %q", got)
	}
	page.Words[2] = Word{Text: "brown", Covered: true}
	if got := kinds(Compare(Print{Words: printed(sentence)}, page)); got != "covered" {
		t.Errorf("kinds %q", got)
	}
}

func TestAHeadOfTheFirstPageAndTheEdge(t *testing.T) {
	words := append(printed(sentence), PrintedWord{Text: "Preprint", Page: 1, Y: 800, Decoration: true})
	page := shown(sentence)
	page.Beyond = []Beyond{{Where: "table", Count: 1, By: 132.4, Text: "a b"}}
	found := Compare(Print{Words: words}, page)
	if kinds(found) != "lost beyond" || !strings.Contains(found[1].Text, "a table stands up to 132 px") {
		t.Errorf("found %+v", found)
	}
}

func TestReadWordsJoinsABrokenWord(t *testing.T) {
	const text = `<page id="page1">
<font name="ABCDEF+cmr10" size="10">
<char c="h" quad="" x="10" y="10" color="#000000"/>
<char c="y" quad="" x="15" y="10" color="#000000"/>
<char c="-" quad="" x="20" y="10" color="#000000"/>
</font>
</line>
<font name="ABCDEF+cmr10" size="10">
<char c="p" quad="" x="10" y="22" color="#000000"/>
<char c="h" quad="" x="15" y="22" color="#000000"/>
</font>
</line>
</page>
`
	words, err := ReadWords(strings.NewReader(text), &Places{})
	if err != nil || len(words) != 1 || words[0].Text != "hy-ph" || words[0].Broken != brokenOwn || words[0].Font != "cmr10" {
		t.Errorf("words %+v, %v", words, err)
	}
}

func TestPlantedFaultsOfPicturesLinesAndLinks(t *testing.T) {
	pictures := Drawings{1: {{0, 0, 200, 100}, {300, 0, 500, 100}}}
	target := "3. Methods"
	link := []PrintedLink{{Page: 1, Words: "Section 2", Dest: "section.2", Line: "2 Results of the study"}}
	for name, one := range map[string]struct {
		print Print
		page  Page
		kinds string
	}{
		"a picture left out": {Print{Drawings: pictures}, Page{Pictures: []ShownPicture{{0, 0, 200, 100, ""}}}, "picture"},
		"parted pictures":    {Print{Drawings: pictures}, Page{Pictures: []ShownPicture{{0, 0, 200, 100, ""}, {0, 200, 200, 100, ""}}}, "picture"},
		"a slanted line":     {Print{Slanted: []SlantedLine{{1, 5, 5}}}, Page{}, "rule"},
		"a link left out":    {Print{Links: link}, Page{}, "link"},
		"a link led astray":  {Print{Links: link}, Page{Links: []ShownLink{{Text: "Section 2", Href: "#s", Target: &target}}}, "target"},
	} {
		if got := kinds(Compare(one.print, one.page)); got != one.kinds {
			t.Errorf("%s: kinds %q, want %q", name, got, one.kinds)
		}
	}
}
