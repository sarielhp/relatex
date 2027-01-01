package pdftag

import (
	"slices"
	"strconv"
	"testing"
)

// A page is 612 × 792 bp. A glyph's baseline and a link's rectangle are both in the layout's
// frame: from the page's top left, y down.

// linkLine paints one line at top: a glyph at x, one bp apart; top is its distance from the page's
// top in the layout's frame.
func linkLine(text string, x, top float64) []paintedGlyph {
	var glyphs []paintedGlyph
	for _, r := range text {
		glyphs = append(glyphs, paintedGlyph{text: string(r), baseline: [2]float64{x, top}, advance: 1})
		x++
	}
	return glyphs
}

// box is the link rectangle (in the layout's frame) over the glyphs from first for count: its top
// above the line, its bottom below it, its x edges half a point outside them.
func box(glyphs []paintedGlyph, first, count int) bounds {
	x, top := glyphs[first].baseline[0], glyphs[first].baseline[1]
	return bounds{x - 0.5, top - 6, x + float64(count) + 0.5, top + 6}
}

// quadOf is a box as /QuadPoints writes it: four corners, each x then y, in the annotation's
// unrotated user space (y up), which is the layout's frame turned over the page's height. The
// numbers are pdfNumber as qpdf's JSON gives them.
func quadOf(b bounds, frame pageFrame) pdfArray {
	number := func(value float64) pdfNumber { return pdfNumber(strconv.FormatFloat(value, 'f', -1, 64)) }
	var points pdfArray
	for _, corner := range [][2]float64{{b[0], b[1]}, {b[2], b[1]}, {b[0], b[3]}, {b[2], b[3]}} {
		ux, uy := frame.user(corner[0], corner[1])
		points = append(points, number(ux), number(uy))
	}
	return points
}

// linkTagger is a tagger with one page of glyphs, each bound to the leaf the owners gave it, and
// the leaves the tree holds.
func linkTagger(painted []paintedGlyph, leaves []string, elements map[string]string) *tagger {
	held := map[glyphRef]string{}
	for ordinal, leaf := range leaves {
		if leaf != "" {
			held[glyphRef{1, ordinal}] = leaf
		}
	}
	b := &builder{leaves: map[string]*selem{}}
	for leaf, role := range elements {
		b.leaves[leaf] = &selem{role: role, leaf: leaf}
	}
	return &tagger{builder: b, painted: map[int][]paintedGlyph{1: painted}, binding: &binding{leafOf: held},
		linkCount: map[string]int{}, linkHosts: map[string]*selem{}}
}

// sameLeaves binds every glyph of the line to leaf.
func sameLeaves(glyphs []paintedGlyph, leaf string) []string { //nolint:unparam // the leaf is part of the binding; the package's other link tests also bind to p
	leaves := make([]string, len(glyphs))
	for index := range leaves {
		leaves[index] = leaf
	}
	return leaves
}

// A link over "[12]" of a paragraph's "see [12] now" becomes a Link kid of the P that holds exactly
// the four glyphs of the citation; the rest of the line stays the P's.
func TestLinkHoldsItsGlyphs(t *testing.T) {
	glyphs := linkLine("see [12] now", 10, 100)
	tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
	element := tagger.bindLink(1, []bounds{box(glyphs, 4, 4)})
	if element == nil || element.role != "Link" || element.leaf != "p#a0" {
		t.Fatalf("link %+v", element)
	}
	if got := tagger.builder.leaves["p"].kids; len(got) != 1 || got[0] != element {
		t.Fatalf("the P's kids %v", got)
	}
	if tagger.builder.leaves["p#a0"] != element {
		t.Fatalf("the link leaf %q is not in the tree", element.leaf)
	}
	for index, glyph := range glyphs {
		want := "p"
		if index >= 4 && index < 8 {
			want = "p#a0"
		}
		if got := tagger.binding.leafOf[glyphRef{1, index}]; got != want {
			t.Errorf("glyph %q %d: leaf %q, want %q", glyph.text, index, got, want)
		}
	}
	// A second link of the same host is the next, #a1. A rectangle away from the text is no link.
	away := bounds{glyphs[9].baseline[0] - 0.5, 40, glyphs[9].baseline[0] + 0.5, 50}
	if next := tagger.bindLink(1, []bounds{away}); next != nil {
		t.Fatalf("a rectangle away from the text holds a glyph: %+v", next)
	}
	second := tagger.bindLink(1, []bounds{box(glyphs, 10, 1)})
	if second == nil || second.leaf != "p#a1" {
		t.Fatalf("second link %+v", second)
	}
}

// A link over a glyph the owners bound to a formula leaves it there and makes no Link: the
// annotation keeps its OBJR alone, beside the formula (linkAnnotations). A link over no glyph of a text leaf is the same.
func TestLinkOverAFormulaIsOBJROnly(t *testing.T) {
	glyphs := linkLine("x=1", 10, 100)
	tagger := linkTagger(glyphs, []string{"p", "f", "f"}, map[string]string{"p": "P", "f": "Formula"})
	if element := tagger.bindLink(1, []bounds{box(glyphs, 1, 2)}); element != nil {
		t.Fatalf("a formula's link holds text: %+v", element)
	}
	if tagger.binding.leafOf[glyphRef{1, 1}] != "f" || len(tagger.builder.leaves["p"].kids) != 0 {
		t.Fatalf("the formula's glyphs moved: %v", tagger.binding.leafOf)
	}
	// The host is the leaf most of the rectangle's glyphs are bound to: here the formula, which is
	// no text leaf, so a paragraph's glyph beside it is not made a link.
	tagger.binding.leafOf[glyphRef{1, 0}] = "f"
	if element := tagger.bindLink(1, []bounds{box(glyphs, 0, 2)}); element != nil {
		t.Fatalf("a formula holds all the glyphs yet a link was made: %+v", element)
	}
}

// A link broken across two lines (two quads) is one Link holding both parts.
func TestLinkQuadsAcrossLines(t *testing.T) {
	first := linkLine("see [12", 10, 100)
	second := linkLine("ab] now", 10, 88)
	glyphs := append(slices.Clone(first), second...)
	tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
	frame := pageFrame{box: [4]float64{0, 0, 612, 792}}
	points := append(quadOf(box(first, 4, 3), frame), quadOf(box(second, 0, 3), frame)...)
	rects := rectangles(pdfDict{"/QuadPoints": points}, frame)
	if len(rects) != 2 {
		t.Fatalf("quads %v", rects)
	}
	element := tagger.bindLink(1, rects)
	if element == nil || element.leaf != "p#a0" {
		t.Fatalf("link %+v", element)
	}
	var held []int
	for index := range glyphs {
		if tagger.binding.leafOf[glyphRef{1, index}] == "p#a0" {
			held = append(held, index)
		}
	}
	if !slices.Equal(held, []int{4, 5, 6, 7, 8, 9}) {
		t.Fatalf("the link holds %v", held)
	}
}

// The order check reads the paragraph with its Link's text in /K order: "see[12]now" for the P, and
// no Link element of its own. collectLeaves lists the same elements the reader finds.
func TestOrderCheckReadsLinkTextInItsHost(t *testing.T) {
	glyphs := linkLine("see [12] now", 10, 100)
	tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
	link := tagger.bindLink(1, []bounds{box(glyphs, 4, 4)})
	tagger.leafText = leafExpectations([]piece{{leaf: "p", kind: pieceText, text: "see [12] now"}})
	// The P's own marked content: "see" and, after the link, "now"; the spaces are artifacts.
	p := &selem{role: "P", leaf: "p", mcrs: []mcr{{page: 1, mcid: 0, first: 0}, {page: 1, mcid: 2, first: 9}}}
	link.mcrs = []mcr{{page: 1, mcid: 1, first: 4}}
	p.kids = []*selem{link}
	var expected []*selem
	collectLeaves(&selem{role: "Document", kids: []*selem{p}}, &expected)
	if len(expected) != 1 || expected[0] != p {
		t.Fatalf("the order check lists %v", expected)
	}
	roles := newGlyphRoles(glyphs)
	texts := map[int]map[int]readText{1: {
		0: glyphText(glyphs, roles, []int{0, 1, 2}),
		1: glyphText(glyphs, roles, []int{4, 5, 6, 7}),
		2: glyphText(glyphs, roles, []int{9, 10, 11}),
	}}
	// The written /K: the P's first mark ("see"), then the Link (its MCID and its OBJR), then the
	// P's rest ("now"). Numbers are read back from qpdf's JSON, so they are pdfNumber as there.
	pdf := func(value int) pdfNumber { return pdfNumber(strconv.Itoa(value)) }
	tree := pdfDict{
		"/S": pdfStringValue("/Document"),
		"/K": pdfArray{
			pdfDict{"/Type": pdfStringValue("/StructElem"), "/S": pdfStringValue("/P"), "/K": pdfArray{
				pdfDict{"/Type": pdfStringValue("/MCR"), "/Pg": pdfStringValue("6 0 R"), "/MCID": pdf(0)},
				pdfDict{"/Type": pdfStringValue("/StructElem"), "/S": pdfStringValue("/Link"), "/K": pdfArray{
					pdfDict{"/Type": pdfStringValue("/MCR"), "/Pg": pdfStringValue("6 0 R"), "/MCID": pdf(1)},
					pdfDict{"/Type": pdfStringValue("/OBJR")},
				}},
				pdfDict{"/Type": pdfStringValue("/MCR"), "/Pg": pdfStringValue("6 0 R"), "/MCID": pdf(2)},
			}},
		},
	}
	reader := &treeReader{file: &pdfFile{}, pageIndex: map[string]int{"6 0 R": 1}, texts: texts}
	if err := reader.walk(tree, 0); err != nil {
		t.Fatal(err)
	}
	if len(reader.found) != 1 || reader.found[0].role != "P" {
		t.Fatalf("read back %+v", reader.found)
	}
	if got := reader.found[0].text.plain; got != "see[12]now" {
		t.Fatalf("the P reads %q, want %q", got, "see[12]now")
	}
	check := tagger.compare(reader.found, expected)
	if check.TextLeaves != 1 || check.TextEqual != 1 || check.Failure != "" || len(check.Mismatches) != 0 {
		t.Fatalf("order check %+v", check)
	}

	// A paragraph whose whole text is its link ("\href{...}{[12]}") has no MCID of its own: my
	// tree lists it all the same, and reads its text from the Link.
	cited := &selem{role: "P", leaf: "q", kids: []*selem{{role: "Link", leaf: "q#a0",
		mcrs: []mcr{{page: 1, mcid: 4, first: 0}}}}}
	var alone []*selem
	collectLeaves(&selem{role: "Document", kids: []*selem{cited}}, &alone)
	if len(alone) != 1 || alone[0] != cited {
		t.Fatalf("a paragraph holding only a link is listed %v", alone)
	}
	onlyLink := pdfDict{
		"/S": pdfStringValue("/Document"),
		"/K": pdfArray{pdfDict{"/Type": pdfStringValue("/StructElem"), "/S": pdfStringValue("/P"), "/K": pdfArray{
			pdfDict{"/Type": pdfStringValue("/StructElem"), "/S": pdfStringValue("/Link"), "/K": pdfArray{
				pdfDict{"/Type": pdfStringValue("/MCR"), "/Pg": pdfStringValue("6 0 R"), "/MCID": pdf(4)},
			}},
		}}},
	}
	texts[1][4] = glyphText(glyphs, roles, []int{4, 5, 6, 7})
	reader = &treeReader{file: &pdfFile{}, pageIndex: map[string]int{"6 0 R": 1}, texts: texts}
	if err := reader.walk(onlyLink, 0); err != nil {
		t.Fatal(err)
	}
	if len(reader.found) != 1 || reader.found[0].role != "P" || reader.found[0].text.plain != "[12]" {
		t.Fatalf("a paragraph holding only a link reads back %+v", reader.found)
	}
}

// A second annotation over a link's text (hyperref may write two over one citation) finds the
// glyphs bound to the first Link: it goes into the Link's host, as before the links held their
// text, not to the end of the document. A Link holding text sorts by its first glyph.
func TestSecondLinkOverLinkedTextGoesToTheHost(t *testing.T) {
	glyphs := linkLine("see [12] now", 10, 100)
	tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
	frame := pageFrame{box: [4]float64{0, 0, 612, 792}}
	first := tagger.bindLink(1, []bounds{box(glyphs, 4, 4)})
	if first == nil || first.first != (glyphRef{1, 4}) {
		t.Fatalf("link %+v", first)
	}
	if again := tagger.bindLink(1, []bounds{box(glyphs, 4, 4)}); again != nil {
		t.Fatalf("a Link holds a Link: %+v", again)
	}
	b := box(glyphs, 4, 4)
	x0, y0 := frame.user(b[0], b[1])
	x1, y1 := frame.user(b[2], b[3])
	number := func(value float64) pdfNumber { return pdfNumber(strconv.FormatFloat(value, 'f', -1, 64)) }
	rect := pdfArray{number(x0), number(y0), number(x1), number(y1)}
	root := &selem{role: "Document"}
	second := &selem{role: "Link"}
	if text := (&treeWriter{t: tagger}).placeLink(second, 1, rect, frame, root); text != "[12]" {
		t.Errorf("the second link lies over %q", text)
	}
	host := tagger.builder.leaves["p"]
	if len(root.kids) != 0 || len(host.kids) != 2 || host.kids[1] != second || second.first != (glyphRef{1, 4}) {
		t.Fatalf("the second link went to %v (root %v)", host.kids, root.kids)
	}
}

// Links over a formula's glyphs hold no text; they follow the formula, in their order, and their annotations are
// described by the text they lie over. A link over nothing the tree holds goes to the document's end.
func TestLinksOverAFormulaFollowIt(t *testing.T) {
	glyphs := linkLine("x=1,2.", 10, 100)
	tagger := linkTagger(glyphs, []string{"f", "f", "f", "f", "f", "p"}, map[string]string{"p": "P", "f": "Formula"})
	formula, after := tagger.builder.leaves["f"], tagger.builder.leaves["p"]
	formula.mcrs, after.mcrs = []mcr{{page: 1}}, []mcr{{page: 1, mcid: 1, first: 5}}
	section := &selem{role: "Sect", kids: []*selem{formula, after}}
	root := &selem{role: "Document", kids: []*selem{section}}
	writer := &treeWriter{t: tagger}
	frame := pageFrame{box: [4]float64{0, 0, 612, 792}}
	place := func(b bounds) (*selem, string) {
		x0, y0 := frame.user(b[0], b[1])
		x1, y1 := frame.user(b[2], b[3])
		var rect pdfArray
		for _, value := range []float64{x0, y0, x1, y1} {
			rect = append(rect, pdfNumber(strconv.FormatFloat(value, 'f', -1, 64)))
		}
		link := &selem{role: "Link", objr: &objectReference{}}
		return link, writer.placeLink(link, 1, rect, frame, root)
	}
	one, text := place(box(glyphs, 2, 1))
	two, second := place(bounds{13.8, 94, 15.2, 106}) // its margin reaches the full stop
	nowhere, none := place(bounds{300, 300, 310, 310})
	if text != "1" || second != "2" || none != "" {
		t.Errorf("texts %q, %q, %q", text, second, none)
	}
	order(root)
	if !slices.Equal(section.kids, []*selem{formula, one, two, after}) || !slices.Equal(root.kids, []*selem{section, nowhere}) {
		t.Errorf("section %v, root %v", section.kids, root.kids)
	}
	// A glyph that the binding gave the paragraph and that a drawn picture holds is the picture's.
	figure := tagger.builder.leaf("Figure", "g")
	section.kids = append(section.kids, figure)
	tagger.pictured = map[glyphRef]string{{1, 5}: "g"}
	if drawn, _ := place(box(glyphs, 5, 1)); section.kids[len(section.kids)-1] != drawn {
		t.Errorf("a link over a picture went to %v", section.kids)
	}
	if got := writer.linkText(pdfDict{}, "1"); got != "Go to 1" {
		t.Errorf("description %q", got)
	}
}

// TestLinkOverArtifacts: a link into the document over glyphs that are no leaf's, or over nothing painted as text, is an
// artifact; one that leads out of it, one that also covers text of the document, one over a figure and one whose Link is known are not.
func TestLinkOverArtifacts(t *testing.T) {
	glyphs := linkLine("head text", 10, 100)
	writer := &treeWriter{file: &pdfFile{patch: map[string]qpdfObject{}}, t: linkTagger(glyphs, []string{"", "", "", "", "", "p", "p", "p", "p"}, map[string]string{"p": "P"})}
	frame := pageFrame{box: [4]float64{0, 0, 612, 792}}
	figure := writer.t.builder.leaf("Figure", "g")
	writer.t.prepared = []*prepared{{number: 1, mapper: &glyphMapper{frame: frame}, objects: map[int]string{0: figure.leaf},
		items: []item{{boxed: true, box: bounds{400, 400, 450, 450}}}}}
	link := func(b bounds, action string) pdfDict {
		x0, y0 := frame.user(b[0], b[1])
		x1, y1 := frame.user(b[2], b[3])
		var rect pdfArray
		for _, value := range []float64{x0, y0, x1, y1} {
			rect = append(rect, pdfNumber(strconv.FormatFloat(value, 'f', -1, 64)))
		}
		return pdfDict{"/Rect": rect, "/A": pdfDict{"/S": pdfStringValue(action)}}
	}
	for index, test := range []struct {
		annot pdfDict
		want  bool
	}{
		{link(box(glyphs, 0, 4), "/GoTo"), true},
		{link(box(glyphs, 0, 4), "/URI"), false},
		{link(box(glyphs, 0, 9), "/GoTo"), false},
		{link(bounds{300, 300, 310, 310}, "/GoTo"), true},
		{link(bounds{300, 300, 310, 310}, "/Named"), true},
		{link(bounds{440, 360, 460, 370}, "/GoTo"), false},
		{link(bounds{440, 391, 460, 399}, "/GoTo"), true}, // the picture touches it
	} {
		writer.file.set("9 0 R", test.annot)
		writer.t.linkElements = nil
		if got := writer.overArtifacts("9 0 R", 1, frame); got != test.want {
			t.Errorf("link %d: %t", index, got)
		}
		writer.t.linkElements = map[string]*selem{"9 0 R": figure}
		if writer.overArtifacts("9 0 R", 1, frame) {
			t.Errorf("link %d with its Link element known is an artifact", index)
		}
	}
	// Over the running head a link out of the document is an artifact once a Link of the text leads there too.
	address := func(uri string) pdfDict {
		annot := link(box(glyphs, 0, 4), "/URI")
		annot["/A"] = pdfDict{"/S": pdfStringValue("/URI"), "/URI": pdfStringValue(uri)}
		return annot
	}
	writer.file.set("9 0 R", address("u:https://orcid.org/1"))
	writer.t.linkElements = map[string]*selem{"8 0 R": figure}
	for uri, want := range map[string]bool{"u:https://orcid.org/1": true, "u:https://orcid.org/2": false} {
		writer.file.set("8 0 R", address(uri))
		if got := writer.overArtifacts("9 0 R", 1, frame); got != want {
			t.Errorf("the text's Link to %s: %t", uri, got)
		}
	}
	icon := address("u:https://orcid.org/1") // drawn beside a name, with no words
	icon["/Rect"] = link(bounds{300, 300, 310, 310}, "/URI")["/Rect"]
	writer.file.set("8 0 R", address("u:https://orcid.org/1"))
	writer.file.set("9 0 R", icon)
	if writer.overArtifacts("9 0 R", 1, frame) {
		t.Error("an icon that leads where the text does is an artifact")
	}
	icon["/Rect"] = link(bounds{}, "/URI")["/Rect"]
	writer.file.set("9 0 R", icon)
	if !writer.overArtifacts("9 0 R", 1, frame) {
		t.Error("a box of no size that leads where the text does is a Link")
	}
}

// TestLinkAroundALink: an annotation over part of a Link's text joins that Link when it leads to the same place, and is one
// of its own when it leads elsewhere or lies over other text too.
func TestLinkAroundALink(t *testing.T) {
	glyphs := linkLine("see Claim 4 now", 10, 100)
	frame := pageFrame{box: [4]float64{0, 0, 612, 792}}
	annotation := func(b bounds, place string) pdfDict {
		x0, y0 := frame.user(b[0], b[1])
		x1, y1 := frame.user(b[2], b[3])
		var rect pdfArray
		for _, value := range []float64{x0, y0, x1, y1} {
			rect = append(rect, pdfNumber(strconv.FormatFloat(value, 'f', -1, 64)))
		}
		return pdfDict{"/Rect": rect, "/A": pdfDict{"/S": pdfStringValue("/GoTo"), "/D": pdfStringValue(place)}}
	}
	tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
	outer := tagger.bindLink(1, []bounds{box(glyphs, 4, 7)})
	outer.objr = &objectReference{object: "9 0 R"}
	writer := &treeWriter{t: tagger, file: &pdfFile{patch: map[string]qpdfObject{}}}
	writer.file.set("9 0 R", annotation(box(glyphs, 4, 7), "u:claim.4"))
	for index, test := range []struct {
		annot pdfDict
		want  *selem
	}{
		{annotation(box(glyphs, 10, 1), "u:claim.4"), outer},
		{annotation(box(glyphs, 10, 1), "u:claim.5"), nil},
		{annotation(box(glyphs, 10, 5), "u:claim.4"), nil},
	} {
		if got := writer.linkAround(test.annot, 1, frame); got != test.want {
			t.Errorf("annotation %d joins %+v", index, got)
		}
	}
}

// linkTo is a link annotation that leads to a place.
func linkTo(place string) pdfDict {
	return pdfDict{"/A": pdfDict{"/S": pdfStringValue("/GoTo"), "/D": pdfStringValue(place)}}
}

// TestLinkInALink: the number of a theorem in a line of the contents, a link of its own over a part of the line's, stands in
// the line's Link; one with the same target, or over the whole line, does not.
func TestLinkInALink(t *testing.T) {
	for _, test := range []struct {
		name         string
		first, count int
		place        string
		want         bool
	}{{"a part", 6, 1, "u:thm.5", true}, {"the same target", 6, 1, "u:section.2", false}, {"the whole line", 0, 9, "u:thm.5", false}} {
		glyphs := linkLine("Proof 5: ab 7", 10, 100)
		tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
		tagger.file = &pdfFile{}
		line := tagger.bindLink(1, []bounds{box(glyphs, 0, 9)})
		bound := map[string]pdfDict{line.leaf: linkTo("u:section.2")}
		inner := tagger.bindInnerLink(1, []bounds{box(glyphs, test.first, test.count)}, linkTo(test.place), bound)
		if got := inner != nil; got != test.want {
			t.Fatalf("%s: a Link in the Link %t", test.name, got)
		}
		if inner == nil {
			continue
		}
		if len(line.kids) != 1 || line.kids[0] != inner || inner.leaf != "p#a0#a0" || linkHost(inner.leaf) != "p" ||
			tagger.binding.leafOf[glyphRef{1, 6}] != inner.leaf || tagger.binding.leafOf[glyphRef{1, 4}] != line.leaf {
			t.Errorf("%s: %+v in %+v", test.name, inner, line)
		}
	}
}

// TestLinkBrokenOverANote: the piece of a broken link that TeX set over a line of a note, mark and all, is none of the
// note's; a link as wide as its text in the note, or in another paragraph, is, and so is one with more of its line beside it.
func TestLinkBrokenOverANote(t *testing.T) {
	text, line := linkLine("long link", 10, 100), linkLine("1 a note", 16, 120)
	wide := bounds{9, 114, 60, 126}
	for _, test := range []struct {
		name string
		note bool
		rect bounds
		want bool
	}{
		{"a line of a note", true, wide, true},
		{"a justified line of a note", true, box(line, 0, 8), true},
		{"a link in a note", true, box(line, 2, 6), false},
		{"another paragraph", false, wide, true},
		{"a link in another paragraph", false, box(line, 0, 8), false},
		{"an end without width", false, bounds{line[2].baseline[0] + 1, 114, line[2].baseline[0] + 1, 126}, true},
		{"its own paragraph", false, box(text, 5, 4), false},
	} {
		glyphs := slices.Concat(text, line)
		leaves := append(sameLeaves(text, "p"), slices.Repeat([]string{"n"}, len(line))...)
		tagger := linkTagger(glyphs, leaves, map[string]string{"p": "P", "n": "P"})
		if test.note {
			tagger.builder.notesByID = map[string]*selem{"note": {role: "FENote", kids: []*selem{tagger.builder.leaves["n"]}}}
		}
		tagger.noted = tagger.builder.noteLeaves()
		last := tagger.bindLink(1, []bounds{box(glyphs, 0, 4)})
		if got := tagger.crossesOther(1, []bounds{test.rect}, last); got != test.want {
			t.Errorf("%s: a piece of the broken link %t", test.name, got)
		}
	}
}
