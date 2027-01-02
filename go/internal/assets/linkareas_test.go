package assets

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/nativetrace"
)

// The words of a link that ocgcolorlinks paints are a shape in the drawing, beside a space that is no word of it (books/0011).
func TestALinkWithoutLettersIsAPlaceWithItsWords(t *testing.T) {
	trace := `<document><page number="1" mediabox="0 0 200 100"><clip_text transform="1 0 0 -1 0 100">` +
		`<span font="F" wmode="0" bidi="0" trm="10 0 0 10"><g unicode="C" glyph="1" x="52" y="60" adv=".7"/><g unicode="h" glyph="2" x="59" y="60" adv=".5"/>` +
		`<g unicode="2" glyph="3" x="67" y="60" adv=".5"/><g unicode="x" glyph="4" x="90" y="60" adv=".5"/></span></clip_text></page></document>`
	document, err := nativetrace.ParseTree([]byte(trace))
	if err != nil {
		t.Fatal(err)
	}
	words := &pageWords{pages: map[int][]printedLetter{1: lettersOf(document)}}
	links := []pictureCitationLink{
		{key: "chapter.2", target: "n-two", page: 1, printed: [4]float64{50, 30, 74, 43}, rect: [4]float64{1, 5, 25, 18}},
		{key: "chapter.3", target: "n-three", page: 1, printed: [4]float64{150, 30, 174, 43}, rect: [4]float64{101, 5, 125, 18}},
	}
	root := parseREXML(`<svg><a href='#n-two'><use data-text=' '/></a><path d='M0 0H9'/><a href='#n-four'><use data-text='D'/></a></svg>`)
	if added := addLinkAreas(root, links, words); added != 0 {
		t.Errorf("%d links more, want none: one had a space, the other no words", added)
	}
	var out strings.Builder
	root.write(&out)
	got := out.String()
	for _, want := range []string{`<svg><use data-text=' '/><path`, `<a href='#n-four'><use`, `aria-label='Ch 2'`, `height='13' pointer-events='all' width='24' x='1' y='5'`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	if strings.Count(got, "<a ") != 2 {
		t.Errorf("want two links: %s", got)
	}
}
