package pdftag

import (
	"slices"
	"strings"
	"testing"
)

// listingTagger is a tagger with one leaf a line, set in columns of 6 bp; the lines after a form feed stand in the page's
// next column.
func listingTagger(lines ...string) (*tagger, []string) {
	tag := &tagger{painted: map[int][]paintedGlyph{}, binding: &binding{leafOf: map[glyphRef]string{}},
		builder: &builder{leaves: map[string]*selem{}}}
	var leaves []string
	left, top := 100.0, 0.0
	for _, line := range lines {
		if rest, ok := strings.CutPrefix(line, "\f"); ok {
			line, left, top = rest, 400, 0
		}
		leaf := "l" + line
		leaves = append(leaves, leaf)
		tag.builder.leaves[leaf] = &selem{role: "Code", leaf: leaf}
		top += 12
		for at, r := range line {
			if r != ' ' {
				tag.binding.leafOf[glyphRef{1, len(tag.painted[1])}] = leaf
				tag.painted[1] = append(tag.painted[1], paintedGlyph{text: string(r), baseline: [2]float64{left + float64(6*at), top}, advance: 5})
			}
		}
	}
	return tag, leaves
}

// TestIndentationOfAListing: a line's first glyph gets as many spaces as the line is set in, in each column of the page
// from that column's own margin; a line number is no indentation.
func TestIndentationOfAListing(t *testing.T) {
	for _, test := range []struct {
		lines []string
		want  []int
	}{
		{[]string{"def f:", "    for i:", "        go", "    return"}, []int{0, 4, 8, 4}},
		{[]string{"if a:", "    go", "\felse:", "  stop"}, []int{0, 4, 0, 2}},
		{[]string{" 9 if a", "10   go", "11", "12 end"}, []int{0, 2, 0, 0}},
		{[]string{"x"}, []int{0}},
	} {
		tag, leaves := listingTagger(test.lines...)
		found := map[glyphRef]joint{}
		byLeaf := tag.textGlyphs()
		for _, leaf := range leaves {
			tag.leafJoints(byLeaf[leaf], readingTexts([]piece{{leaf: leaf, kind: pieceText, text: strings.TrimPrefix(leaf, "l")}})[leaf], found)
		}
		tag.indent(leaves, byLeaf, found)
		var got []int
		for _, leaf := range leaves {
			most := 0
			for _, ref := range byLeaf[leaf] {
				most = max(most, found[ref].before)
			}
			got = append(got, most)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%q: %v, want %v", test.lines, got, test.want)
		}
	}
}

// TestALineThatStartsWithAFormula: the text behind the formula is not set in by its width.
func TestALineThatStartsWithAFormula(t *testing.T) {
	text, math := contentItem{Type: "text", Text: "3  "}, contentItem{Type: "math"}
	for want, items := range map[bool][]contentItem{true: {text, math, {Type: "text", Text: ";"}}, false: {text, {Type: "text", Text: "if "}, math}} {
		if startsWithFormula(items) != want {
			t.Errorf("%v: not %v", items, want)
		}
	}
	tag, leaves := listingTagger("go", "      ;") // a formula stands before the semicolon
	for _, want := range []int{6, 0} {
		found, byLeaf := map[glyphRef]joint{}, tag.textGlyphs()
		tag.indent(leaves, byLeaf, found)
		if got := found[byLeaf[leaves[1]][0]].before; got != want {
			t.Errorf("%d spaces, want %d", got, want)
		}
		tag.builder.leadByFormula(leaves[1])
	}
}

// TestNumberPaintedBehindItsLine: lineno's number, painted after the line it stands before, is read first; a line that
// ends in its own first digits right of them, or begins with them, keeps its order.
func TestNumberPaintedBehindItsLine(t *testing.T) {
	for _, test := range []struct {
		line, text string
		numberAt   float64
		want       string
	}{
		{"go(k)12", "12 go(k)", 40, "12go(k)"},
		{"x-7", "7 x-", 40, "7x-"},
		{"7go7", "7go7", 200, "7go7"},
		{"12", "12", 100, "12"},
	} {
		tag, leaves := listingTagger(test.line)
		leaf := leaves[0]
		tag.builder.listings = [][]string{leaves}
		tag.leafText = leafExpectations([]piece{{leaf: leaf, kind: pieceText, text: test.text}})
		digits := len(test.line) - len(strings.TrimRight(test.line, "0123456789"))
		for at := range digits {
			tag.painted[1][len(test.line)-digits+at].baseline[0] = test.numberAt + float64(6*at)
		}
		tag.leadNumbers()
		read := ""
		for _, c := range tag.readRunes(tag.textGlyphs()[leaf]) {
			read += string(c.r)
		}
		if read != test.want {
			t.Errorf("%q read %q, want %q", test.line, read, test.want)
		}
	}
	line := &selem{leaf: "l", mcrs: []mcr{{page: 1, mcid: 0, first: 5}, {page: 1, mcid: 1, first: 9, lead: true}}}
	if order(line); line.mcrs[0].mcid != 1 {
		t.Errorf("content %+v", line.mcrs)
	}
}

// TestListingElements: each line a paragraph holding a Code element.
func TestListingElements(t *testing.T) {
	line := func(text string) node {
		return node{ID: text, Type: "paragraph", Content: []contentItem{{Type: "text", Text: text}}}
	}
	b := newBuilder(&document{Nodes: map[string]node{"c": {ID: "c", Type: "code", Children: []string{"if a:", "go"}}, "if a:": line("if a:"), "go": line("go")}})
	element := b.build("c")[0]
	if element.role != "Div" || len(element.kids) != 2 || !slices.Equal(b.listings[0], []string{"if a:", "go"}) {
		t.Fatalf("listing %+v, lines %v", element, b.listings)
	}
	if first := element.kids[0]; first.role != "P" || first.leaf != "" || len(first.kids) != 1 || first.kids[0].role != "Code" || b.leaves["if a:"] != first.kids[0] {
		t.Errorf("line %+v", first)
	}
}
