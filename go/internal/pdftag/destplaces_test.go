package pdftag

import (
	"math"
	"testing"
)

// pageOf places the elements of a tree on page 1, in its order: each line from left to right, its letters 6 bp high above the baseline.
func pageOf(root *selem, lines map[*selem][]bounds) *elementPlaces {
	p := &elementPlaces{parents: map[*selem]*selem{}, spots: map[int][]spot{}}
	p.adopt(root)
	var place func(element *selem)
	place = func(element *selem) {
		for _, box := range lines[element] {
			p.spots[1] = append(p.spots[1], spot{element: element, box: box})
		}
		for _, kid := range element.kids {
			place(kid)
		}
	}
	place(root)
	return p
}

func lineAt(left, right, baseline float64) bounds { return bounds{left, baseline - 6, right, baseline} }

// A place in one column names what stands there, not the element at the same height in the other (papers4/1086: the link
// to [1] named [16]), and the line below its anchor, not the one it is raised to.
func TestAPlaceNamesItsOwnColumnAndLine(t *testing.T) {
	left1, left2, right := &selem{role: "Lbl"}, &selem{role: "Lbl"}, &selem{role: "Lbl"}
	p := pageOf(&selem{role: "Document", kids: []*selem{left1, left2, right}},
		map[*selem][]bounds{left1: {lineAt(57, 70, 216)}, left2: {lineAt(57, 70, 228), lineAt(75, 300, 227)}, right: {lineAt(318, 330, 223)}})
	for name, test := range map[string]struct {
		at   place
		want *selem
	}{
		"the left column":              {place{1, 57.5, 205}, left1},
		"a raised anchor":              {place{1, 57.5, 215}, left2},
		"the right column":             {place{1, 318, 212}, right},
		"an anchor left of its column": {place{1, 291, 211}, right},
		"no left end":                  {place{1, math.NaN(), 212}, right},
		"below everything":             {place{1, 57.5, 700}, left2},
		"nothing on a page":            {place{2, 57.5, 0}, nil},
	} {
		if got := p.at(test.at); got != test.want {
			t.Errorf("%s: another element (role %v)", name, got)
		}
	}
}

// The place of an entry in the second column, a little left of it, is nearer to a line of the first (papers6/0484).
func TestAPlaceIsNotBehindWhatItMarks(t *testing.T) {
	text, entry := &selem{role: "P"}, &selem{role: "Lbl"}
	p := pageOf(&selem{role: "Document", kids: []*selem{text, entry}},
		map[*selem][]bounds{text: {lineAt(82, 300.7, 445.8)}, entry: {lineAt(315.6, 326, 452.2)}})
	for _, x := range []float64{310.6, 296} { // behind the line and over its end (papers5/1226)
		if p.at(place{1, x, 437.3}) != entry {
			t.Errorf("the place at %v names the line it stands behind", x)
		}
	}
}

// A heading in the middle of its column is nearer than the text after it, and not a line of the next column.
func TestAPlaceBeforeACentredHeading(t *testing.T) {
	heading, text, beside := &selem{role: "H1"}, &selem{role: "P"}, &selem{role: "P"}
	root := &selem{role: "Document", kids: []*selem{heading, text, beside}}
	lines := []bounds{lineAt(67, 300, 242), lineAt(57, 300, 254), lineAt(57, 300, 266)}
	p := pageOf(root, map[*selem][]bounds{heading: {lineAt(150, 210, 216)}, text: lines, beside: {lineAt(318, 560, 212)}})
	if got := p.at(place{1, 57, 200}); got != heading {
		t.Errorf("the place names %+v", got)
	}
	p = pageOf(root, map[*selem][]bounds{text: lines, beside: {lineAt(318, 560, 238)}})
	if got := p.at(place{1, 57, 230}); got != text {
		t.Errorf("the place names the other column, %+v", got)
	}
}

// A place at the foot of a page stands before what the next page begins with, after its floats.
func TestAPlaceAtTheFootOfAPage(t *testing.T) {
	text, float, next := &selem{role: "P"}, &selem{role: "Aside"}, &selem{role: "P"}
	p := pageOf(&selem{role: "Document", kids: []*selem{text, float, next}}, map[*selem][]bounds{text: {lineAt(57, 300, 700)}})
	if got := p.at(place{1, 57, 700}); got != text {
		t.Errorf("on the last page the place names %+v", got)
	}
	p.spots[2] = []spot{{element: float, box: lineAt(57, 300, 80)}, {element: next, box: lineAt(57, 300, 200)}}
	if got := p.at(place{1, 57, 700}); got != next {
		t.Errorf("before a page break the place names %+v", got)
	}
}

// The notes at the foot of the page are nothing below a place in the text (books/0007: section 2.6, whose heading opens the next page);
// a note has its own place right above it.
func TestAPlaceAboveTheNotesOfAPage(t *testing.T) {
	text, words, next := &selem{role: "P"}, &selem{role: "P"}, &selem{role: "H1"}
	note := &selem{role: "FENote", kids: []*selem{words}}
	p := pageOf(&selem{role: "Document", kids: []*selem{text, note, next}}, map[*selem][]bounds{text: {lineAt(72, 500, 672)}, words: {lineAt(84, 500, 711)}})
	p.spots[2] = []spot{{element: next, box: lineAt(72, 300, 120)}}
	if got := p.at(place{1, 72, 677}); got != next {
		t.Errorf("a place in the text names %+v", got)
	}
	if got := p.at(place{1, 84, 700}); got != words {
		t.Errorf("the place of the note names %+v", got)
	}
}

// A place at the top of a float names the float, one before a table in it the table, and one inside what stands there. Of
// two figures side by side each is named by its own place.
func TestAPlaceBeforeAFloatNamesIt(t *testing.T) {
	head, cell, caption := &selem{role: "TH", leaf: "h"}, &selem{role: "TD", leaf: "c"}, &selem{role: "Caption", leaf: "k"}
	table := &selem{role: "Table", kids: []*selem{{role: "TR", kids: []*selem{head}}, {role: "TR", kids: []*selem{cell}}}}
	float := &selem{role: "Aside", kids: []*selem{caption, table}}
	one, two := &selem{role: "Figure"}, &selem{role: "Figure"}
	first, second := &selem{role: groupRole, kids: []*selem{one}}, &selem{role: groupRole, kids: []*selem{two}}
	pair := &selem{role: "Aside", kids: []*selem{first, second}}
	text := &selem{role: "P", leaf: "p"}
	p := pageOf(&selem{role: "Document", kids: []*selem{{role: groupRole, kids: []*selem{float, text, pair}}}}, map[*selem][]bounds{
		caption: {lineAt(100, 200, 90)}, head: {lineAt(60, 80, 110)}, cell: {lineAt(60, 80, 122)}, text: {lineAt(50, 300, 150)},
		one: {{90, 210, 140, 260}}, two: {{210, 210, 260, 260}}})
	for name, test := range map[string]struct {
		at   place
		want *selem
	}{
		"the float":      {place{1, 50, 75}, float},
		"the table":      {place{1, 50, 98}, table},
		"a later row":    {place{1, 50, 113}, cell},
		"the text":       {place{1, 50, 140}, text},
		"the one figure": {place{1, 50, 205}, first},
		"the other":      {place{1, 200, 205}, second},
	} {
		if got := p.at(test.at); got != test.want {
			t.Errorf("%s: another element (%+v)", name, got)
		}
	}
}

// The text of a link or formula in a paragraph is the paragraph's; what the tree does not hold has no block.
func TestABlockIsTheOutermostTextElement(t *testing.T) {
	link := &selem{role: "Link", leaf: "p#a0"}
	formula := &selem{role: "Formula", leaf: "f", kids: []*selem{link}}
	p := &selem{role: "P", leaf: "p", kids: []*selem{formula}}
	places := pageOf(&selem{role: "Document", kids: []*selem{p}}, nil)
	if places.block(link) != p || places.block(p) != p || places.block(&selem{role: "P"}) != nil {
		t.Error("wrong blocks")
	}
}

// Turned text has its top where its letters end, not above its baseline.
func TestTheBodyOfTurnedText(t *testing.T) {
	flat := paintedGlyph{baseline: [2]float64{10, 100}, advance: 5}
	up := paintedGlyph{baseline: [2]float64{10, 100}, fall: -5}
	if got, want := flat.body(10), (bounds{10, 94, 15, 100}); got != want {
		t.Errorf("a line's %v, want %v", got, want)
	}
	if got, want := up.body(10), (bounds{10, 95, 10, 100}); got != want {
		t.Errorf("turned text's %v, want %v", got, want)
	}
}

// TestAPlaceInAPicture: a place at half the height of a numbered diagram names the number before it, or else the picture, but
// one just above a line of text, such as a caption, the text (papers3/0853, equation 7.5).
func TestAPlaceInAPicture(t *testing.T) {
	number, diagram, text := &selem{role: "P"}, &selem{role: "P"}, &selem{role: "P"}
	root := &selem{role: "Document", kids: []*selem{number, diagram, text}}
	picture := spot{element: diagram, box: bounds{190, 60, 350, 150}, picture: true}
	p := pageOf(root, map[*selem][]bounds{number: {lineAt(100, 120, 112)}, text: {lineAt(100, 400, 162)}})
	p.spots[1] = append(p.spots[1], picture)
	for _, test := range []struct {
		name     string
		at       place
		numbered bool
		want     *selem
	}{
		{"a numbered diagram", place{1, 178, 100}, true, number},
		{"a diagram without a number", place{1, 178, 100}, false, diagram},
		{"the line below the picture", place{1, 200, 148}, true, text},
		{"left of the picture", place{1, 100, 114}, true, text},
	} {
		p.numbers = map[*selem]bool{number: test.numbered}
		if got := p.at(test.at); got != test.want {
			t.Errorf("%s: another element, %p of %p", test.name, got, test.want)
		}
	}
	if !numberAlone.MatchString("(7.5)") || !numberAlone.MatchString("(A.8a)") || numberAlone.MatchString("(see 7.5)") || numberAlone.MatchString("(7.5) holds") {
		t.Error("what a number alone is")
	}
}

// TestAPlaceBehindAParagraph: a place right behind a paragraph's last word marks what follows it, the first of a group of
// equations (papers2/0477, equation 48); one behind an earlier line, or before a second column, marks what stands beside it.
func TestAPlaceBehindAParagraph(t *testing.T) {
	text, formula, beside := &selem{role: "P"}, &selem{role: "Formula"}, &selem{role: "P"}
	root := &selem{role: "Document", kids: []*selem{text, formula, beside}}
	lines := map[*selem][]bounds{text: {lineAt(50, 300, 100), lineAt(50, 240, 112)}, formula: {lineAt(80, 300, 134)}, beside: {lineAt(312, 560, 112)}}
	for name, test := range map[string]struct {
		at   place
		want *selem
	}{
		"behind the last word":   {place{1, 243, 100}, formula},
		"behind an earlier line": {place{1, 303, 88}, beside},
		"in the last line":       {place{1, 200, 100}, text},
	} {
		if got := pageOf(root, lines).at(test.at); got != test.want {
			t.Errorf("%s: another element, %+v", name, got)
		}
	}
	// In larger type, or with more between the lines, the place stands higher.
	large := map[*selem][]bounds{text: {{50, 114, 250, 121}}, formula: {{80, 140, 300, 147}}}
	if got := pageOf(root, large).at(place{1, 254, 100.5}); got != formula {
		t.Errorf("in larger type: another element, %+v", got)
	}
	lines[text][1] = lineAt(50, 300, 112)
	if got := pageOf(root, lines).at(place{1, 303, 100}); got != beside {
		t.Errorf("before the second column: another element, %+v", got)
	}
}

// TestAPlaceInANumberedRow: the place of an equation stands at the right end of its first row, inside the number. A mark
// of the row below it that begins there is no better.
func TestAPlaceInANumberedRow(t *testing.T) {
	first, second := &selem{role: "Formula"}, &selem{role: "Formula"}
	p := pageOf(&selem{role: "Document", kids: []*selem{first, second}}, map[*selem][]bounds{
		first: {{218, 424, 290, 430}}, second: {{57, 440, 262, 446}, {278, 432, 282, 438}}})
	if got := p.at(place{1, 278.8, 418.6}); got != first {
		t.Error("the second row")
	}
}

// TestAPlaceBesideTheRestOfALine: a bracket that hangs higher in its line than the letters is not where the line begins, and a
// line whose pieces stand on other baselines ends with the last of them.
func TestAPlaceBesideTheRestOfALine(t *testing.T) {
	label, item := &selem{role: "Lbl"}, &selem{role: "P"}
	p := &elementPlaces{parents: map[*selem]*selem{}, spots: map[int][]spot{}, begun: map[*selem]bool{}}
	p.adopt(&selem{role: "Document", kids: []*selem{label, item}})
	p.add(1, label, bounds{95, 169, 103, 175})
	p.add(1, item, bounds{108, 169, 430, 175})
	p.add(1, item, bounds{434, 161, 438, 167})
	if got := p.at(place{1, 72, 160}); got != label {
		t.Errorf("%+v", got)
	}
	var list []spot
	for y := 100.0; y < 200; y += 14 {
		list = append(list, spot{box: bounds{65, y - 7, 128, y}}, spot{box: bounds{129, y - 11, 132, y - 4}}, spot{box: bounds{134, y - 7, 532, y}})
	}
	list = append(list, spot{box: bounds{65, 300, 532, 307}})
	if got := columnEnd(list, 65); got != 532 {
		t.Errorf("a column's end %v", got)
	}
}

// TestThePlaceOfASlide: a place at the page's upper edge names what stands highest, a title far from it too.
func TestThePlaceOfASlide(t *testing.T) {
	title, text := &selem{role: "H1"}, &selem{role: "P"}
	p := pageOf(&selem{role: "Document", kids: []*selem{title, text}}, map[*selem][]bounds{
		title: {lineAt(280, 355, 33)}, text: {lineAt(32, 280, 68), lineAt(32, 280, 82), lineAt(32, 280, 96)}})
	if got := p.at(place{1, 9.9, -1}); got != title {
		t.Error("the text below the title")
	}
}

// What a page shows: a glyph below its edge is not on it, also when the page is turned.
func TestAPageShowsWhatIsInsideIt(t *testing.T) {
	for _, c := range []struct {
		rotate int
		at     bounds
		want   bool
	}{{0, bounds{50, 790, 60, 800}, true}, {0, bounds{50, 900, 60, 910}, false}, {0, bounds{700, 50, 710, 60}, false}, {90, bounds{700, 50, 710, 60}, true}} {
		if got := (pageFrame{box: [4]float64{0, 0, 600, 800}, rotate: c.rotate}).shows(c.at); got != c.want {
			t.Errorf("a page turned by %d shows %v: %v", c.rotate, c.at, got)
		}
	}
}

// An entry that goes on at the head of the next column begins at the foot of the first; a table begins at the corner of its cells.
func TestTheTopOfAnElementIsWhereItBegins(t *testing.T) {
	entry, table := &selem{role: "P"}, &selem{role: "Table"}
	p := pageOf(&selem{role: "Document", kids: []*selem{entry, table}}, map[*selem][]bounds{
		entry: {{54, 700, 290, 707}, {64, 711, 290, 718}, {330, 50, 560, 57}}, table: {{100, 305, 200, 312}, {90, 320, 150, 327}, {250, 303, 300, 312}}})
	for element, want := range map[*selem]place{entry: {1, 54, 700 - aboveLetters}, table: {1, 90, 303 - aboveLetters}} {
		if got, stands := p.top(element); got != want || !stands {
			t.Errorf("the %s begins at %v, want %v", element.role, got, want)
		}
	}
}
