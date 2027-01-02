package pdftag

import (
	"slices"
	"strings"
	"testing"
)

// TestTheElementADestinationMarks: the document's element where it stands on the page, the whole float of a caption, and what the
// place shows of the element where it is nearer.
func TestTheElementADestinationMarks(t *testing.T) {
	above, below := &selem{role: "P"}, &selem{role: "P"}
	head := &selem{role: "P"}
	float := &selem{role: "Aside", kids: []*selem{{role: "Figure"}, {role: "Caption", kids: []*selem{head}}}}
	number, text, rest := &selem{role: "Lbl"}, &selem{role: "P"}, &selem{role: "P"}
	item := &selem{role: "LI", kids: []*selem{number, {role: "LBody", kids: []*selem{text, rest}}}}
	root := &selem{role: "Document", kids: []*selem{above, float, below, item}}
	places := pageOf(root, map[*selem][]bounds{above: {lineAt(50, 300, 100)}, head: {lineAt(50, 300, 200)}, below: {lineAt(50, 300, 230)},
		number: {lineAt(50, 60, 260)}, text: {lineAt(65, 300, 260)}, rest: {lineAt(65, 300, 280)}})
	for name, test := range map[string]struct {
		known knownTarget
		at    place
		want  *selem
		away  bool
	}{
		"a caption's, below the float": {knownTarget{element: head}, place{1, 50, 215}, float, false},
		"nothing known":                {knownTarget{}, place{1, 50, 215}, below, false},
		"on another page":              {knownTarget{element: head}, place{2, 50, 215}, places.at(place{2, 50, 215}), false},
		"certain, on another page":     {knownTarget{element: head, certain: true}, place{2, 50, 215}, float, true},
		"text on another page":         {knownTarget{element: below, certain: true}, place{2, 50, 215}, below, true},
		"an item's, at its number":     {knownTarget{element: text}, place{1, 50, 245}, number, false},
		"an item's, behind it":         {knownTarget{element: text}, place{1, 50, 90}, item, false},
		"a later paragraph of an item": {knownTarget{element: rest}, place{1, 50, 90}, rest, false},
	} {
		if got, away := places.marked(test.known, test.at); got != test.want || away != test.away {
			t.Errorf("%s: %+v, away %v", name, got, away)
		}
	}
}

// TestTheRowAnEquationBeginsWith: a reference leads to the first row of its equation, whose last one has the number, and not to
// a row of the equation before it.
func TestTheRowAnEquationBeginsWith(t *testing.T) {
	rows := []*selem{{role: "Formula", alt: "(1) a = b"}, {role: "Formula", alt: "c = d"}, {role: "Formula", alt: "(2)"}}
	first, number := &selem{role: "Formula", alt: "e ="}, &selem{role: "Formula", alt: "f (2)"}
	places := pageOf(&selem{role: "Document", kids: append(slices.Clone(rows), &selem{role: "P"}, first, number)}, map[*selem][]bounds{rows[0]: {lineAt(80, 300, 100)}, rows[1]: {lineAt(80, 300, 120)},
		rows[2]: {lineAt(290, 300, 140)}})
	places.spots[3] = []spot{{element: first, box: lineAt(80, 300, 120)}, {element: number, box: lineAt(80, 300, 140)}}
	for top, want := range map[float64]*selem{85: rows[2], 105: rows[1], 125: rows[2]} {
		if got, _ := places.marked(knownTarget{element: rows[2]}, place{1, 80, top}); got != want {
			t.Errorf("at %v: %+v", top, got)
		}
	}
	certain := knownTarget{element: rows[2], certain: true, numbers: func(other *selem) bool { return other == number }}
	if got, away := places.marked(certain, place{2, 80, 100}); got != rows[1] || !away {
		t.Errorf("from another page: %+v, away %v", got, away)
	}
	// The equation at the place has the number itself.
	if got, away := places.marked(certain, place{3, 80, 100}); got != first || away {
		t.Errorf("with the number at the place: %+v, away %v", got, away)
	}
	if at, stands := places.top(rows[1]); !stands || at != (place{1, 80, rowTop(places, rows[1]) - aboveLetters}) {
		t.Errorf("the top of a row: %v", at)
	}
}

// TestALabelInADisplayWithoutANumber: the number that a link prints is that of the proof the display is in (books/0004, "Eq. (39)").
func TestALabelInADisplayWithoutANumber(t *testing.T) {
	proof, plain, numbered := &selem{role: "P"}, &selem{role: "Formula", alt: "a = b"}, &selem{role: "Formula", alt: "c = d (7)"}
	places := pageOf(&selem{role: "Document", kids: []*selem{proof, plain, {role: "P"}, numbered}}, map[*selem][]bounds{
		proof: {lineAt(80, 300, 100)}, plain: {lineAt(80, 300, 120)}, numbered: {lineAt(80, 300, 140)}})
	no := func(*selem) bool { return false }
	for name, test := range map[string]struct {
		known knownTarget
		want  *selem
	}{
		"of a display without a number": {knownTarget{element: plain, numbers: no}, proof},
		"of one that shows it":          {knownTarget{element: plain, certain: true, numbers: no}, plain},
		"of one with another number":    {knownTarget{element: numbered, numbers: no}, numbered},
	} {
		if got, away := places.marked(test.known, place{1, 80, 85}); got != test.want || away {
			t.Errorf("%s: %+v, away %v", name, got, away)
		}
	}
}

// A mark that prints no number stands at the end of a paragraph, before the display (books/0007, the pages of its index of symbols).
func TestALabelRightBeforeADisplay(t *testing.T) {
	words, display, after := &selem{role: "P"}, &selem{role: "Formula", alt: "a = b"}, &selem{role: "P"}
	places := pageOf(&selem{role: "Document", kids: []*selem{words, display, after}}, map[*selem][]bounds{
		words: {lineAt(80, 300, 100)}, display: {lineAt(80, 300, 120)}, after: {lineAt(80, 300, 140)}})
	no := func(*selem) bool { return false }
	for name, test := range map[string]struct {
		known knownTarget
		top   float64
		want  *selem
	}{
		"before the display":      {knownTarget{element: words, numbers: no}, 105, display},
		"in the words":            {knownTarget{element: words, numbers: no}, 85, words},
		"words with the number":   {knownTarget{element: words, certain: true, numbers: no}, 105, words},
		"before other words":      {knownTarget{element: words, numbers: no}, 125, words},
		"the words after a place": {knownTarget{element: after, numbers: no}, 105, after},
	} {
		if got, away := places.marked(test.known, place{1, 80, test.top}); got != test.want || away {
			t.Errorf("%s: %+v, away %v", name, got, away)
		}
	}
}

// A mark before a list, and one at the end of an item, before the next one (books/0007).
func TestALabelRightBeforeAListOrAnItem(t *testing.T) {
	words, first, second := &selem{role: "P"}, &selem{role: "P"}, &selem{role: "P"}
	item := func(text *selem) *selem {
		return &selem{role: "LI", kids: []*selem{{role: "LBody", kids: []*selem{text}}}}
	}
	list := &selem{role: "L", kids: []*selem{item(first), item(second)}}
	places := pageOf(&selem{role: "Document", kids: []*selem{words, list}}, map[*selem][]bounds{
		words: {lineAt(80, 300, 100)}, first: {lineAt(100, 200, 120)}, second: {lineAt(100, 200, 140)}})
	no := func(*selem) bool { return false }
	behind := func(text *selem) place {
		box := places.spots[1][slices.IndexFunc(places.spots[1], func(s spot) bool { return s.element == text })].box
		return place{1, box[2] + 3, box[1] - 1}
	}
	for name, test := range map[string]struct{ from, want *selem }{
		"before the list": {words, list}, "before the next item": {first, list.kids[1]}, "behind the last item": {second, second},
	} {
		if got, away := places.marked(knownTarget{element: test.from, numbers: no}, behind(test.from)); got != test.want || away {
			t.Errorf("%s: %+v, away %v", name, got, away)
		}
	}
}

// A key in the lists of two sections on one page: the entry that the citation's place stands at.
func TestTheEntryOfTheListACitationMeans(t *testing.T) {
	var items, texts, labels []*selem
	lines := map[*selem][]bounds{}
	for at := range 2 {
		label, text := &selem{role: "Lbl"}, &selem{role: "P"}
		items = append(items, &selem{role: "LI", kids: []*selem{label, {role: "LBody", kids: []*selem{text}}}})
		labels, texts = append(labels, label), append(texts, text)
		base := float64(200 * (at + 1))
		lines[label], lines[text] = []bounds{lineAt(50, 80, base)}, []bounds{lineAt(95, 300, base)}
	}
	places := pageOf(&selem{role: "Document", kids: []*selem{{role: "L", kids: items[:1]}, {role: "L", kids: items[1:]}}}, lines)
	for at, label := range labels {
		if got, away := places.marked(knownTarget{element: texts[0], same: texts}, place{1, 50, float64(200*(at+1)) - 15}); got != label || away {
			t.Errorf("list %d: %+v, away %v", at+1, got, away)
		}
	}
}

// The page of a label behind a list, which has its section's number: the place shows more than the heading far above it (books/0014).
func TestThePageOfALabelBehindAList(t *testing.T) {
	head, text := &selem{role: "H2"}, &selem{role: "P"}
	places := pageOf(&selem{role: "Document", kids: []*selem{head, text}}, map[*selem][]bounds{
		head: {lineAt(50, 300, 100)}, text: {lineAt(50, 300, 300)}})
	no := func(*selem) bool { return false }
	for name, test := range map[string]struct {
		page bool
		top  float64
		want *selem
	}{
		"the page": {true, 285, text}, "the number": {false, 285, head}, "the page of the heading itself": {true, 85, head},
	} {
		if got, away := places.marked(knownTarget{element: head, numbers: no, page: test.page}, place{1, 50, test.top}); got != test.want || away {
			t.Errorf("%s: %+v, away %v", name, got, away)
		}
	}
}

// TestTheNodesLinksLeadTo: each link has the node of the reference in its text; one with two references, or none, has no node.
func TestTheNodesLinksLeadTo(t *testing.T) {
	text := func(from string) contentItem { return contentItem{Type: "text", Text: from} }
	refers := func(number, node string) contentItem {
		return contentItem{Type: "reference", Text: number, Target: node}
	}
	b := newBuilder(&document{BlockOrder: []string{"p"}, Nodes: map[string]node{"p": {ID: "p", Type: "paragraph",
		Content: []contentItem{text("see "), refers("3", "x"), text(", "), refers("4", "y"), text(", "), refers("5", "z"), text("6")}}}})
	b.build("p")
	tagger := &tagger{builder: b, painted: map[int][]paintedGlyph{}, binding: &binding{leafOf: map[glyphRef]string{}}, linkCount: map[string]int{},
		linkHosts: map[string]*selem{}}
	for index, letter := range "see3,4,56" {
		tagger.painted[1] = append(tagger.painted[1], paintedGlyph{text: string(letter), baseline: [2]float64{float64(10 * index), 100}, advance: 5})
		tagger.binding.leafOf[glyphRef{1, index}] = "p"
	}
	one, two, none := tagger.newLink(b.leaves["p"], 1, []int{3}), tagger.newLink(b.leaves["p"], 1, []int{5, 6, 7}), tagger.newLink(b.leaves["p"], 1, []int{8})
	references := tagger.linkTargets()
	if references[one.leaf] != (linkReference{node: "x", number: "3"}) || references[two.leaf].node != "" || references[none.leaf].node != "" {
		t.Errorf("%v", references)
	}
}

// TestTheNumberAnElementShows: an element on another page is certain when it has the number that the link prints.
func TestTheNumberAnElementShows(t *testing.T) {
	b := newBuilder(&document{Nodes: map[string]node{}})
	tagger := &tagger{builder: b}
	for _, test := range []struct {
		text, number string
		want         bool
	}{
		{"Theorem S.1. Assume", "S.1", true}, {"Theorem S.10. Assume", "S.1", false}, {"Sub-Problem 1 (Power)", "1", true}, {"[7] A. Author", "7", true},
		{"4.2. Observations", "4.2", true}, {"4.2.1 Observations", "4.2", false}, {"By Theorem 3 it holds", "3", false}, {"Table 12: Data", "1", false}, {"Text", "", false},
	} {
		b.doc.Nodes["p"] = node{ID: "p", Type: "paragraph", Content: []contentItem{{Type: "text", Text: test.text}}}
		b.build("p")
		if got := tagger.shows(test.number)(b.leaves["p"]); got != test.want {
			t.Errorf("%q in %q: %v", test.number, test.text, got)
		}
	}
	b.doc.Nodes["c"] = node{ID: "c", Type: "paragraph", Content: []contentItem{{Type: "text", Text: "Table 1: Data"}}}
	b.build("c")
	cell := &selem{role: "Table", kids: []*selem{{role: "TR", kids: []*selem{b.leaves["c"]}}}}
	if caption := (&selem{role: "Aside", kids: []*selem{{role: "Caption", kids: []*selem{b.leaves["c"]}}}}); !tagger.shows("1")(caption) || tagger.shows("1")(cell) {
		t.Error("a caption has the number of its float, a cell has not")
	}
	for alt, want := range map[string]bool{"(B1) a = b": true, "a = b (B1)": true, "a = b": false, "(B12) a = b": false, "f (B1) = 2": false} {
		if got := tagger.shows("(B1)")(&selem{role: "Formula", alt: alt}); got != want {
			t.Errorf("%q: %v", alt, got)
		}
	}
}

func rowTop(places *elementPlaces, row *selem) float64 {
	for _, s := range places.spots[1] {
		if s.element == row {
			return s.box[1]
		}
	}
	return 0
}

// TestTheKeyOfAnEntry: hyperref and biblatex name the place of a bibliography's entry after its key; one that two entries have
// tells neither for certain.
func TestTheKeyOfAnEntry(t *testing.T) {
	b := newBuilder(&document{Nodes: map[string]node{"n": {}}})
	for _, entry := range [][2]string{{"Best_2003", "n"}, {"Twice", "o"}, {"Twice", "q"}, {"x", "r"}, {"team@x", "n"}} {
		b.doc.Citations.Entries = append(b.doc.Citations.Entries, citedEntry{Key: entry[0], Blocks: []string{entry[1]}})
	}
	for key, want := range map[string]string{"cite.Best_2003": "n", "cite.0@Best_2003": "n", "cite.team@x": "n", "cite.12@team@x": "n", "cite.Twice": "o q", "cite.Best": "", "Best_2003": ""} {
		if got := strings.Join(b.entriesOf(key), " "); got != want {
			t.Errorf("%s: %q", key, got)
		}
	}
}
