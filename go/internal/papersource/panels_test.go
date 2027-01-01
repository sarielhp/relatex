// suite: unit
package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/reading"
)

// panelPage is a document of paragraphs a, b, ... with their words, each letter in the place the test gives it.
func panelPage(texts ...string) *panelMarker {
	width := int64(400 * 65781.76)
	doc := &paperdoc.Document{Root: "d", PageGeometry: &paperdoc.PageGeometry{ColumnWidthSP: &width}, Nodes: map[string]*paperdoc.Node{"d": {ID: "d", Type: "document"}}}
	for at, text := range texts {
		id := string(rune('a' + at))
		doc.Nodes[id] = &paperdoc.Node{ID: id, Type: "paragraph", Extra: map[string]any{"provenance": map[string]any{"inspection_key": id}}, Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
		doc.Nodes["d"].Children = append(doc.Nodes["d"].Children, id)
		doc.BlockOrder = append(doc.BlockOrder, id)
	}
	return &panelMarker{source: &Source{}, doc: doc, blocks: map[string]*panelBlock{}, letters: map[string][]printedLetter{}, starts: map[reading.SlotKey]bool{}}
}

// print puts the letters of a paragraph at a height of a page.
func (m *panelMarker) print(id string, page int, y float64, panels ...pdfpaint.PagePanel) {
	if m.blocks[id] == nil {
		m.blocks[id] = &panelBlock{}
	}
	slot := reading.SlotKey{Owner: 1, Slot: int64(len(m.letters[id]) + 1)}
	m.blocks[id].add(page, [2]float64{200, y}, panels, slot, 1)
	m.letters[id] = append(m.letters[id], printedLetter{page: page, slot: slot, count: 1, base: y, size: 10})
}

func (m *panelMarker) numbers() []int64 {
	var numbers []int64
	for _, id := range m.doc.Nodes["d"].Children {
		number := int64(0)
		if panel := m.doc.Nodes[id].Panel; panel != nil {
			number = panel.Number
		}
		numbers = append(numbers, number)
	}
	return numbers
}

var grayBox = pdfpaint.PagePanel{Box: [4]float64{100, 100, 500, 200}, Fill: "#cccccc"}

// groundRule is the ground of a \colorbox of a width in bp, in the colour of grayBox.
func groundRule(width float64) *paperdoc.Span {
	wide, tall, none := int64(width*65781.76), int64(100*65781.76), int64(0)
	back, color := -wide, "#cccccc"
	return &paperdoc.Span{Type: "rule", WidthSP: &wide, HeightSP: &tall, DepthSP: &none, MarginLeftSP: &none, MarginRightSP: &back, Color: &color}
}

func TestMarkPanels(t *testing.T) {
	narrow, next := grayBox, grayBox
	narrow.Box[2] = 300
	next.Box = [4]float64{100, 60, 500, 90}
	for name, test := range map[string]struct {
		set  func(*panelMarker)
		want []int64
	}{
		"two paragraphs in one box": {func(m *panelMarker) {
			m.print("a", 1, 50, grayBox)
			m.print("b", 1, 120, grayBox)
			m.print("c", 1, 150, grayBox)
		}, []int64{0, 1, 1}},
		"a paragraph half in the box": {func(m *panelMarker) {
			m.print("a", 1, 120, grayBox)
			m.print("b", 1, 150, grayBox)
			m.print("b", 1, 250, grayBox)
			m.print("c", 1, 260, grayBox)
		}, []int64{1, 0, 0}},
		"a box narrower than the column": {func(m *panelMarker) {
			m.print("a", 1, 120, narrow)
		}, []int64{0, 0, 0}},
		"a narrower box whose ground TeX's record has": {func(m *panelMarker) {
			m.doc.Nodes["a"].Content = []*paperdoc.Span{groundRule(200)}
			m.print("b", 1, 120, narrow)
		}, []int64{1, 1, 0}},
		"a narrower box on another ground": {func(m *panelMarker) {
			m.doc.Nodes["a"].Content = []*paperdoc.Span{groundRule(150)}
			m.print("b", 1, 120, narrow)
		}, []int64{0, 0, 0}},
		"the words of a statement": {func(m *panelMarker) {
			m.doc.Nodes["a"].Type = "theorem"
			m.print("a", 1, 120, grayBox)
		}, []int64{0, 0, 0}},
		"two boxes": {func(m *panelMarker) {
			m.print("a", 1, 120, grayBox, next)
			m.print("b", 1, 80, grayBox, next)
			m.print("c", 1, 300, grayBox, next)
		}, []int64{1, 2, 0}},
	} {
		marker := panelPage("x", "yz", "z")
		test.set(marker)
		marker.children("d")
		if got := marker.numbers(); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

// TeX breaks a box where its page is full; one of the same look on the next page is another where the first page has room.
func TestAPanelGoesOnWhereItsPageIsFull(t *testing.T) {
	next := pdfpaint.PagePanel{Box: [4]float64{100, 60, 500, 90}, Fill: "#cccccc"}
	narrow := next
	narrow.Box[2] = 480
	for name, test := range map[string]struct {
		foot, below float64
		next        pdfpaint.PagePanel
		want        []int64
	}{
		"a full page":   {240, 0, next, []int64{1, 1}},
		"room below":    {600, 0, next, []int64{1, 2}},
		"notes below":   {600, 230, next, []int64{1, 1}},
		"another width": {240, 0, narrow, []int64{1, 2}},
	} {
		marker := panelPage("x", "y")
		marker.print("a", 1, 120, grayBox)
		marker.print("b", 2, 80, test.next)
		marker.foot = test.foot
		if test.below > 0 {
			marker.lines = map[int][]letterPlace{1: {{150, 160, test.below}}}
		}
		marker.children("d")
		if got := marker.numbers(); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

// A box TeX's record has as one paragraph is its title and its paragraphs.
func TestSplitPanelParagraphs(t *testing.T) {
	marker := panelPage("Ti")
	node, blank, one, two := marker.doc.Nodes["a"], " ", " on", "tw"
	node.Content = append(node.Content, &paperdoc.Span{Type: "text", Text: &one}, &paperdoc.Span{Type: "text", Text: &blank, LineBreak: true},
		&paperdoc.Span{Type: "text", Text: &two})
	panel := grayBox
	panel.Title, panel.TitleFill = [4]float64{100, 100, 500, 120}, "#0000ff"
	for _, y := range []float64{110, 110, 130, 130, 160, 160} {
		marker.print("a", 1, y, panel)
	}
	marker.starts[reading.SlotKey{Owner: 1, Slot: 5}] = true
	marker.children("d")
	var got []string
	for _, id := range marker.doc.Nodes["d"].Children {
		own := marker.doc.Nodes[id]
		if own.Panel == nil || own.Panel.Number != 1 || own.Panel.Title != (len(got) == 0) || len(own.Content) != 1 {
			t.Errorf("paragraph %d: %+v of %d spans", len(got), own.Panel, len(own.Content))
			continue
		}
		got = append(got, *own.Content[0].Text+" "+own.Panel.Fill)
	}
	if want := []string{"Ti #0000ff", "on #cccccc", "tw #cccccc"}; !slices.Equal(got, want) || len(marker.doc.BlockOrder) != 3 {
		t.Errorf("%v, want %v", got, want)
	}
}

// A class that begins two columns behind the start of the document has half the width from that page on.
func TestPanelColumn(t *testing.T) {
	text, sep, page, two := int64(65781760*5), int64(65781760/5), int64(2), true
	geometry := &paperdoc.PageGeometry{TextWidthSP: &text, ColumnWidthSP: &text, ColumnSepSP: &sep, Deltas: []paperdoc.PageGeometryDelta{{Page: &page, TwoColumn: &two}}}
	whole := bigPoints(text)
	for at, want := range map[int]float64{1: whole, 2: (whole - bigPoints(sep)) / 2, 3: (whole - bigPoints(sep)) / 2} {
		if got := panelColumn(geometry, at); got != want {
			t.Errorf("page %d: %g, want %g", at, got, want)
		}
	}
}
