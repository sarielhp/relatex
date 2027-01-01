// suite: unit
package papersource

import (
	"cmp"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestLinesOfAnAddressStandClose(t *testing.T) {
	const size = 10 * 65781
	column := reading.Extent{Left: 100, Right: 400}
	type line struct {
		left, right, base float64
	}
	address := []line{{100, 160, 500}, {100, 260, 512}}
	for name, test := range map[string]struct {
		lines []line
		page  int
		align string
		in    string  // the kind of the block around them
		edge  float64 // of the lines of another paragraph
		want  bool
	}{
		"right behind each other":    {lines: address, want: true},
		"an empty line between them": {lines: []line{{100, 160, 500}, {100, 260, 524}}},
		"a little room between them": {lines: []line{{100, 160, 500}, {100, 260, 515}}},
		"with an indent":             {lines: []line{{115, 160, 500}, {115, 260, 512}}},
		"the second with an indent":  {lines: []line{{100, 160, 500}, {115, 260, 512}}},
		"at the indent of a text":    {lines: address, edge: 85},
		"in the other column":        {lines: address, edge: 20, want: true},
		"behind a full line":         {lines: []line{{100, 385, 500}, {100, 260, 512}}},
		"on the next page":           {lines: address, page: 1},
		"in the middle":              {lines: address, align: "center"},
		"in a listing":               {lines: address, in: "code"},
	} {
		document := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{"root": {ID: "root", Type: cmp.Or(test.in, "document"), Children: []string{"a", "b"}}}}
		reader := &lineReader{lines: map[string][]reading.Extent{}, places: map[string][]linePlace{}, texts: map[string][]*wordsOfLine{}}
		for at, id := range []string{"a", "b"} {
			text, own := "words", test.lines[at]
			document.Nodes[id] = &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
			if test.align != "" {
				document.Nodes[id].Align = &test.align
			}
			reader.lines[id] = []reading.Extent{{Left: own.left, Right: own.right}}
			reader.places[id] = []linePlace{{1 + at*test.page, own.base}}
			reader.texts[id] = []*wordsOfLine{{size: size, firstWord: own.left + 25}}
		}
		if test.edge > 0 {
			document.Nodes["text"] = &paperdoc.Node{ID: "text", Type: "paragraph"}
			reader.lines["text"] = []reading.Extent{{Left: test.edge + 15, Right: 400}, {Left: test.edge, Right: 400}}
			reader.places["text"] = []linePlace{{1, 100}, {1, 112}}
		}
		reader.markCloseLines(document, []reading.Extent{column})
		if document.Nodes["a"].Close || document.Nodes["b"].Close != test.want {
			t.Errorf("%s: close %v, want %v", name, document.Nodes["b"].Close, test.want)
		}
	}
}

// \linespread moves the lines of the paragraphs apart, and those of an address with them.
func TestDistanceOfLinesIsThatOfTheText(t *testing.T) {
	const size = 10 * 65781
	reader := &lineReader{places: map[string][]linePlace{"p": {{1, 100}, {1, 118}, {1, 136}}}, texts: map[string][]*wordsOfLine{"p": {{size: size}, {size: size}, {size: size}}}}
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"p": {ID: "p", Type: "paragraph"}}}
	if ratio := reader.lineRatio(document); ratio < 1.79 || ratio > 1.81 {
		t.Errorf("ratio %v, want 1.8", ratio)
	}
	if ratio := (&lineReader{}).lineRatio(document); ratio != usualLineRatio {
		t.Errorf("without lines: %v", ratio)
	}
}

// The lines of a title are centred, in larger letters, and right under each other; the authors stand further below, in smaller ones.
func TestLinesOfATitleStandClose(t *testing.T) {
	normal := int64(10 * 65781)
	for name, test := range map[string]struct {
		distance    float64
		size, other int64
		left        bool
		want        bool
	}{
		"the next line":           {distance: 21, size: 17, other: 17, want: true},
		"with room between":       {distance: 30, size: 17, other: 17},
		"in another size":         {distance: 18, size: 17, other: 14},
		"in the size of the text": {distance: 12, size: 10, other: 10},
		"not centred":             {distance: 21, size: 17, other: 17, left: true},
	} {
		document := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{"root": {ID: "root", Type: "document", Children: []string{"a", "b"}}},
			PageGeometry: &paperdoc.PageGeometry{NormalSizeSP: &normal}}
		reader := &lineReader{lines: map[string][]reading.Extent{}, places: map[string][]linePlace{}, texts: map[string][]*wordsOfLine{}}
		for at, id := range []string{"a", "b"} {
			text, centred := "words", reading.Centred
			document.Nodes[id] = &paperdoc.Node{ID: id, Type: "paragraph", Align: &centred, Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
			if test.left {
				document.Nodes[id].Align = nil
			}
			reader.lines[id] = []reading.Extent{{Left: 150, Right: 300}}
			reader.places[id] = []linePlace{{1, 100 + float64(at)*test.distance}}
			reader.texts[id] = []*wordsOfLine{{size: []int64{test.size, test.other}[at] * 65781}}
		}
		reader.markCloseLines(document, []reading.Extent{{Left: 100, Right: 400}})
		if got := document.Nodes["b"].Close; got != test.want {
			t.Errorf("%s: close %v, want %v", name, got, test.want)
		}
	}
}
