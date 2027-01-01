// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestNumberOfADiagramStandsBesideIt(t *testing.T) {
	const bp = 65782
	words := func(id, text string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
	}
	picture := &paperdoc.Node{ID: "picture", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image"}}}
	places := map[*paperdoc.Node][]printedRun{picture: {{pageNum: 3, left: 200 * bp, top: 100 * bp, boxes: [][4]int64{{0, 0, 100 * bp, 60 * bp}}}}}
	for name, test := range map[string]struct {
		text string
		line linePlace
		left float64
		want bool
	}{
		"in the row of the picture": {"(5.10)", linePlace{3, 130}, 50, true},
		"on another page":           {"(5.10)", linePlace{4, 130}, 50, false},
		"above the picture":         {"(5.10)", linePlace{3, 80}, 50, false},
		"inside the picture":        {"(5.10)", linePlace{3, 130}, 240, false},
		"words in brackets":         {"(see below)", linePlace{3, 130}, 50, false},
	} {
		picture.Beside = false
		number := words("number", test.text)
		document := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{"number": number, "picture": picture,
			"root": {ID: "root", Type: "document", Children: []string{"number", "picture"}}}}
		besideNumbers(document, places, map[string][]*wordsOfLine{"number": {{own: reading.Extent{Left: test.left, Right: test.left + 30}}}}, map[string]linePlace{"number": test.line})
		if picture.Beside != test.want {
			t.Errorf("%s: beside %v, want %v", name, picture.Beside, test.want)
		}
	}
}

func TestLettersOfADiagramAreNotWordsOfItsNumber(t *testing.T) {
	const bp = 65782
	page := glyphMapPage{Page: 1, Metrics: map[string][]int64{"1:40": {4 * bp, 0, 0}, "1:65": {8 * bp, 0, 0}}}
	g := &page.Glyphs
	g.Text, g.Char, g.Font, g.Picture = []string{"(", "A", "B"}, []int64{40, 65, 65}, []int64{1, 1, 1}, glyphPictureColumn{0, 1, 1}
	g.Formula, g.Flags = []int64{0, 3, 4}, []int64{1, 0, 1}
	line := &wordsOfLine{}
	for at, left := range []float64{100, 200, 240} {
		line.glyph(page, at, left, left+8)
	}
	if want := (reading.Extent{Left: 100, Right: 108}); line.own != want {
		t.Errorf("the number stands at %v, want %v", line.own, want)
	}
}
