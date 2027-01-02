package pdftag

import (
	"slices"
	"testing"
)

// A link that goes past the margin has the letters there, when it goes on in the next line without a space; letters before a
// space, and those between two links that lead elsewhere, stay the text's.
func TestTheLettersPastTheMarginAreTheLinks(t *testing.T) {
	first, second := linkLine("seea/b/c", 10, 100), linkLine("d/e", 10, 88)
	glyphs := slices.Concat(first, second)
	same, other := pdfDict{"/A": pdfStringValue("/one")}, pdfDict{"/A": pdfStringValue("/two")}
	for _, test := range []struct {
		name   string
		next   pdfDict
		spaced bool
		want   []int
	}{
		{"one link", same, false, []int{6, 7}},
		{"a space between", same, true, nil},
		{"two links", other, false, nil},
	} {
		painted := slices.Clone(glyphs)
		painted[6].spaced = test.spaced
		tagger := linkTagger(painted, sameLeaves(painted, "p"), map[string]string{"p": "P"})
		tagger.file = &pdfFile{}
		links := []linkAnnot{{page: 1, annot: same, rects: []bounds{box(first, 3, 3)}}, {page: 1, annot: test.next, rects: []bounds{box(second, 0, 3)}}}
		if got := tagger.pastMargin(links); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}
