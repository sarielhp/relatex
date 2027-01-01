package pdftag

import (
	"slices"
	"testing"
)

func textItems(texts ...string) []contentItem {
	items := []contentItem{}
	for _, text := range texts {
		items = append(items, contentItem{Type: "text", Text: text})
	}
	return items
}

// An item's label, the first characters of its first paragraph, is the LI's Lbl before its LBody,
// and its own piece: the paragraph keeps the rest. A number opens an ordered list's item only; a
// bullet any item's.
func TestListItemLabelIsLbl(t *testing.T) {
	doc := &document{Root: "d", Nodes: map[string]node{
		"d":  {ID: "d", Type: "document", Children: []string{"ol", "ul"}},
		"ol": {ID: "ol", Type: "ordered_list", Children: []string{"i1", "i2"}},
		"i1": {ID: "i1", Type: "list_item", Children: []string{"p1"}},
		"p1": {ID: "p1", Type: "paragraph", Content: textItems("(a) What is ", "it?")},
		"i2": {ID: "i2", Type: "list_item", Children: []string{"p2"}},
		"p2": {ID: "p2", Type: "paragraph", Content: textItems("Plain words")},
		"ul": {ID: "ul", Type: "unordered_list", Children: []string{"i3", "i4"}},
		"i3": {ID: "i3", Type: "list_item", Children: []string{"p3"}},
		"p3": {ID: "p3", Type: "paragraph", Content: textItems("•", " point")},
		"i4": {ID: "i4", Type: "list_item", Children: []string{"p4"}},
		"p4": {ID: "p4", Type: "paragraph", Content: textItems("2. not a label here")},
	}, BlockOrder: []string{"p1", "p2", "p3", "p4"}}
	b := newBuilder(doc)
	built := b.build("d")
	lists := built[0].kids
	if got := roles(lists[0].kids[0].kids); !slices.Equal(got, []string{"Lbl", "LBody"}) {
		t.Fatalf("numbered item: %v", got)
	}
	if got := roles(lists[0].kids[1].kids); !slices.Equal(got, []string{"LBody"}) {
		t.Fatalf("item without a label: %v", got)
	}
	if got := roles(lists[1].kids[0].kids); !slices.Equal(got, []string{"Lbl", "LBody"}) {
		t.Fatalf("bullet item: %v", got)
	}
	if got := roles(lists[1].kids[1].kids); !slices.Equal(got, []string{"LBody"}) {
		t.Fatalf("a number in an unordered list: %v", got)
	}
	var texts []string
	for _, p := range b.pieces() {
		texts = append(texts, p.leaf+"="+p.text)
	}
	want := []string{"p1#lbl=(a)", "p1=What is ", "p1=it?", "p2=Plain words", "p3#lbl=•", "p3=", "p3= point",
		"p4=2. not a label here"}
	if !slices.Equal(texts, want) {
		t.Fatalf("pieces %q", texts)
	}
}

// The owners give an item's label to its paragraph: the paragraph's first glyphs, in paint order,
// become the label's when they spell it; otherwise the label returns to the paragraph.
func TestLabelGlyphsFromOwners(t *testing.T) {
	b := newBuilder(&document{})
	b.textLabels = map[string]itemLabel{"p": {text: "1.", cut: 3}, "q": {text: "•", cut: 4}}
	painted := []paintedGlyph{{text: "1"}, {text: "."}, {text: "W"}, {text: "x"}, {text: "y"}}
	tagger := &tagger{builder: b, painted: map[int][]paintedGlyph{1: painted}, binding: &binding{leafOf: map[glyphRef]string{
		{1, 2}: "p", {1, 0}: "p", {1, 1}: "p", {1, 3}: "q", {1, 4}: "q"}}}
	if !tagger.bindLabels() {
		t.Fatal("q's label does not spell its glyphs and returns")
	}
	got := []string{}
	for index := range painted {
		got = append(got, tagger.binding.leafOf[glyphRef{1, index}])
	}
	if !slices.Equal(got, []string{"p#lbl", "p#lbl", "p", "q", "q"}) {
		t.Fatalf("leaves %v", got)
	}
	if _, kept := b.textLabels["q"]; kept {
		t.Fatal("q's label returned")
	}
}

// The package tasks sets the label's box behind that of the text; a label the document does not name as whole texts stays at the start.
func TestLabelGlyphsBehindTheText(t *testing.T) {
	b := newBuilder(&document{})
	b.textLabels = map[string]itemLabel{"p": {text: "a)", whole: 1}, "q": {text: "[x]", cut: 4}}
	painted := []paintedGlyph{{text: "a"}, {text: ")"}, {text: "a"}, {text: ")"}, {text: "W"}, {text: "[x]"}}
	painted[0].text = "W"
	// "1. 1. May": the text begins as its label does, which stands at its left.
	b.textLabels["r"] = itemLabel{text: "1.", whole: 1}
	for index, letter := range []string{"1", ".", "M", "1", "."} {
		painted = append(painted, paintedGlyph{text: letter, baseline: [2]float64{[]float64{20, 25, 30, 5, 10}[index], 70}})
	}
	tagger := &tagger{builder: b, painted: map[int][]paintedGlyph{1: painted}, binding: &binding{leafOf: map[glyphRef]string{
		{1, 0}: "p", {1, 1}: "p", {1, 2}: "p", {1, 3}: "p", {1, 4}: "q", {1, 5}: "q",
		{1, 6}: "r", {1, 7}: "r", {1, 8}: "r", {1, 9}: "r", {1, 10}: "r"}}}
	tagger.bindLabels()
	got := []string{}
	for index := range painted {
		got = append(got, tagger.binding.leafOf[glyphRef{1, index}])
	}
	if !slices.Equal(got, []string{"p", "p", "p#lbl", "p#lbl", "q", "q", "r", "r", "r", "r#lbl", "r#lbl"}) {
		t.Fatalf("leaves %v", got)
	}
}

// The paragraph that prints the front matter's title (a \thanks mark after it) is a Title holding
// it; a later one is not.
func TestTitleParagraph(t *testing.T) {
	doc := &document{Nodes: map[string]node{
		"t": {ID: "t", Type: "paragraph", Content: textItems("A Study of  Things", "∗")},
		"a": {ID: "a", Type: "paragraph", Content: textItems("A Study of Things")},
	}}
	doc.Frontmatter.Title = "A study of things"
	b := newBuilder(doc)
	root := &selem{role: "Document", kids: []*selem{b.leaf("P", "t"), b.leaf("P", "a")}}
	b.markTitle(root)
	if got := roles(root.kids); !slices.Equal(got, []string{"Title", "P"}) || root.kids[0].kids[0].leaf != "t" {
		t.Fatalf("roles %v", got)
	}
}

// Paragraphs that name the document's headings and end with a page number are a TOC of TOCI, each
// holding its paragraph; one such paragraph alone is not.
func TestContentsEntries(t *testing.T) {
	doc := &document{Nodes: map[string]node{
		"h1": {ID: "h1", Type: "heading", Content: textItems("1 Introduction")},
		"h2": {ID: "h2", Type: "heading", Content: textItems("3.6 Equation groups")},
		"e1": {ID: "e1", Type: "paragraph", Content: textItems("1 Introduction 1")},
		"e2": {ID: "e2", Type: "paragraph", Content: textItems("3.6 Equation groups . . . . 12")},
		"e3": {ID: "e3", Type: "paragraph", Content: textItems("Introduction iv")},
		"x":  {ID: "x", Type: "paragraph", Content: textItems("Some text 3")},
		"e4": {ID: "e4", Type: "paragraph", Content: textItems("1 Introduction 1")},
	}, BlockOrder: []string{"h1", "h2"}}
	b := newBuilder(doc)
	h1, h2 := b.leaf("H1", "h1"), b.leaf("H2", "h2")
	section := &selem{role: "Sect"}
	for _, id := range []string{"e3", "e1", "e2", "x", "e4"} {
		section.kids = append(section.kids, b.leaf("P", id))
	}
	b.markContents(&selem{role: "Document", kids: []*selem{section}})
	if got := roles(section.kids); !slices.Equal(got, []string{"TOC", "P", "P"}) {
		t.Fatalf("roles %v", got)
	}
	if got := roles(section.kids[0].kids); !slices.Equal(got, []string{"TOCI", "TOCI", "TOCI"}) {
		t.Fatalf("entries %v", got)
	}
	entries := section.kids[0].kids
	if entries[2].kids[0].leaf != "e2" {
		t.Fatal("a TOCI holds its paragraph")
	}
	if entries[0].ref != h1 || entries[1].ref != h1 || entries[2].ref != h2 {
		t.Fatal("each TOCI refers to its heading")
	}
}

// An entry that names a heading out of the order of the list is the short title of another heading: \section[Results]{Preliminary results}
// before the sections Methods, Notes and Results.
func TestAContentsEntryOutOfOrderRefersToNoHeading(t *testing.T) {
	doc := &document{Nodes: map[string]node{}}
	b := newBuilder(doc)
	section := &selem{role: "Sect"}
	for _, name := range []string{"Preliminary results", "Methods", "Notes", "Results"} {
		doc.Nodes["h"+name] = node{ID: "h" + name, Type: "heading", Content: textItems(name)}
		doc.BlockOrder = append(doc.BlockOrder, "h"+name)
		b.leaf("H1", "h"+name)
	}
	for _, name := range []string{"Results", "Methods", "Notes"} {
		doc.Nodes["e"+name] = node{ID: "e" + name, Type: "paragraph", Content: textItems(name + " 1")}
		section.kids = append(section.kids, b.leaf("P", "e"+name))
	}
	b.markContents(&selem{role: "Document", kids: []*selem{section}})
	entries := section.kids[0].kids
	if entries[0].ref != nil || entries[1].ref != b.leaves["hMethods"] || entries[2].ref != b.leaves["hNotes"] {
		t.Fatalf("%v %v %v", entries[0].ref, entries[1].ref, entries[2].ref)
	}
}

// A TOCI whose heading was pruned (papers3/0629: no glyph of the heading bound to it) can name no
// /Ref (PDF/UA-2 8.2.5.8): its paragraph leaves the TOC, which splits around it; a TOC whose
// entries all keep their headings stays as it is.
func TestContentsEntryWithoutHeadingLeavesItsTOC(t *testing.T) {
	h1, h2, h3 := &selem{role: "H1", mcrs: []mcr{{page: 1, mcid: 0, first: 0}}}, &selem{role: "H1"}, &selem{role: "H1", mcrs: []mcr{{page: 1, mcid: 1, first: 1}}}
	entry := func(target *selem) *selem {
		return &selem{role: "TOCI", ref: target, kids: []*selem{{role: "P", mcrs: []mcr{{page: 1, mcid: 2, first: 2}}}}}
	}
	lost := entry(h2)
	contents := &selem{role: "TOC", kids: []*selem{entry(h1), lost, entry(h3), entry(h1)}}
	whole := &selem{role: "TOC", kids: []*selem{entry(h1), entry(h3)}}
	root := &selem{role: "Document", kids: []*selem{h1, contents, h2, h3, whole}}
	if !prune(root) {
		t.Fatal("pruned all")
	}
	settleContents(root)
	if got := roles(root.kids); !slices.Equal(got, []string{"H1", "TOC", "P", "TOC", "H1", "TOC"}) {
		t.Fatalf("roles %v", got)
	}
	if root.kids[2] != lost.kids[0] || len(root.kids[1].kids) != 1 || len(root.kids[3].kids) != 2 || root.kids[5] != whole {
		t.Fatal("the lost entry's paragraph stands between the TOCs of the others")
	}
}

// A run of paragraphs that open with a bracketed key (a bibliography) is an L, each paragraph an LI
// with its key as Lbl; its label is a piece of its own.
func TestReferencesAreAList(t *testing.T) {
	doc := &document{Nodes: map[string]node{
		"r1": {ID: "r1", Type: "paragraph", Content: textItems("[Gup00] A. Gupta.")},
		"r2": {ID: "r2", Type: "paragraph", Content: textItems("[12] B. Chazelle.")},
		"x":  {ID: "x", Type: "paragraph", Content: textItems("[a b] not a key")},
		"r3": {ID: "r3", Type: "paragraph", Content: textItems("[CRT05] alone")},
	}, BlockOrder: []string{"r1", "r2", "x", "r3"}}
	b := newBuilder(doc)
	section := &selem{role: "Sect"}
	for _, id := range doc.BlockOrder {
		section.kids = append(section.kids, b.leaf("P", id))
	}
	b.markReferences(section)
	if got := roles(section.kids); !slices.Equal(got, []string{"L", "P", "P"}) {
		t.Fatalf("roles %v", got)
	}
	if got := roles(section.kids[0].kids[0].kids); !slices.Equal(got, []string{"Lbl", "LBody"}) {
		t.Fatalf("item %v", got)
	}
	pieces := b.pieces()
	if pieces[0].leaf != "r1#lbl" || pieces[0].text != "[Gup00]" || pieces[1].text != "A. Gupta." {
		t.Fatalf("pieces %v", pieces[:2])
	}
	entry := newBuilder(&document{Nodes: map[string]node{
		"e": {ID: "e", Type: "paragraph", Content: []contentItem{{Type: "text", Text: " M. Bernhardt.", Entry: 34}}}}})
	if label, ok := entry.referenceEntry(&selem{role: "P", leaf: "e"}); !ok || label.text != "[34]" || label.cut != 0 {
		t.Fatalf("a marked entry's label is its number, which its text does not hold: %v", label)
	}
}

// An entry of several paragraphs, or with a display between them, is one item with one label (papers6/0544, papers3/0528);
// a paragraph of another entry is not a part of it, one that opens with a word in brackets is.
func TestAnEntryOfSeveralBlocksIsOneItem(t *testing.T) {
	entry := func(id, text string, number int) node {
		return node{ID: id, Type: "paragraph", Content: []contentItem{{Type: "text", Text: text, Entry: number}}}
	}
	doc := &document{Nodes: map[string]node{
		"a": entry("a", "[1] A. Gupta.", 1), "b": entry("b", "[Preprint] https://a.example", 1),
		"c": entry("c", "[2] The time is", 2), "d": {ID: "d", Type: "display_math", Children: []string{"m"},
			Content: []contentItem{{Type: "math", Node: "m", Entry: 2}}},
		"m": {ID: "m", Type: "math"}, "e": entry("e", "where it is short.", 2),
		"f": entry("f", "[3] B. Chazelle.", 3), "g": entry("g", "An address.", 0),
	}}
	b := newBuilder(doc)
	section := &selem{role: "Sect"}
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		section.kids = append(section.kids, b.build(id)...)
	}
	b.markReferences(section)
	if got := roles(section.kids); !slices.Equal(got, []string{"L", "P"}) {
		t.Fatalf("roles %v", got)
	}
	for index, want := range [][]string{{"P", "P"}, {"P", "Formula", "P"}, {"P"}} {
		item := section.kids[0].kids[index]
		if got := roles(item.kids); !slices.Equal(got, []string{"Lbl", "LBody"}) || !slices.Equal(roles(item.kids[1].kids), want) {
			t.Fatalf("item %d: %v with %v, want %v", index, got, roles(item.kids[1].kids), want)
		}
	}
	if len(b.textLabels) != 3 {
		t.Fatalf("labels %v", b.textLabels)
	}
	alone := &selem{role: "Sect", kids: append(b.build("a"), b.build("b")...)}
	b.markReferences(alone)
	if got := roles(alone.kids); !slices.Equal(got, []string{"P", "P"}) {
		t.Fatalf("one entry alone: %v", got)
	}
}

// An entry alone under a heading its bibliography goes on under ("References II", slides/0019) is a list of one; behind other
// text, or without a list before it, it is a paragraph.
func TestAnEntryAloneUnderASecondHeadingIsAList(t *testing.T) {
	entry := func(id string, number int) node {
		return node{ID: id, Type: "paragraph", Content: []contentItem{{Type: "text", Text: "An author", Entry: number}}}
	}
	b := newBuilder(&document{Nodes: map[string]node{"a": entry("a", 1), "b": entry("b", 2), "c": entry("c", 3), "x": entry("x", 0)}})
	for _, test := range []struct{ kids, want []string }{
		{[]string{"H2", "a", "b", "H2", "c"}, []string{"H2", "L", "H2", "L"}},
		{[]string{"H2", "a", "b", "x", "c"}, []string{"H2", "L", "P", "P"}},
		{[]string{"a", "b", "H2", "x"}, []string{"L", "H2", "P"}},
		{[]string{"H2", "a", "H2", "b"}, []string{"H2", "P", "H2", "P"}},
	} {
		section := &selem{role: "Sect"}
		for _, kid := range test.kids {
			if kid == "H2" {
				section.kids = append(section.kids, &selem{role: kid})
			} else {
				section.kids = append(section.kids, &selem{role: "P", leaf: kid})
			}
		}
		b.markReferences(section)
		if got := roles(section.kids); !slices.Equal(got, test.want) {
			t.Errorf("%v: %v, want %v", test.kids, got, test.want)
		}
	}
}

// A note's mark set as a formula ($^{*}$) is owned by its math node, which is no leaf: the glyph
// goes to the note's block, whose text opens with the mark (papers 0016, 0073, 0390).
func TestNoteMarkGlyphGoesToItsBlock(t *testing.T) {
	note := node{ID: "n", Type: "note", Children: []string{"q"}}
	note.Labels = append(note.Labels, noteLabel{Block: "q", Math: "m", Text: "∗"})
	b := newBuilder(&document{NoteOrder: []string{"n"}, Nodes: map[string]node{"n": note}})
	if got := b.noteMarkLeaf("m"); got != "" {
		t.Fatalf("a block that is no leaf took the mark: %q", got)
	}
	b.leaf("P", "q")
	if got := b.noteMarkLeaf("m"); got != "q" {
		t.Fatalf("mark leaf %q, want q", got)
	}
	if got := b.noteMarkLeaf("other"); got != "" {
		t.Fatalf("another node took a mark: %q", got)
	}
}

// The glyphs the owners give a numbered display itself (its "(13)") bind to the display's last
// formula; any other node, and a display without a formula leaf, binds none.
func TestEquationNumberLeaf(t *testing.T) {
	display := node{ID: "d", Type: "display_math", Content: []contentItem{{Type: "math", Node: "m1"}, {Type: "math", Node: "m2"},
		{Type: "text", Text: "(13)"}}}
	b := newBuilder(&document{Nodes: map[string]node{"d": display, "p": {ID: "p", Type: "paragraph"}}})
	if got := b.equationNumberLeaf("d"); got != "" {
		t.Fatalf("a display without formula leaves took the number: %q", got)
	}
	b.leaf("Formula", "m1")
	b.leaf("Formula", "m2")
	if got := b.equationNumberLeaf("d"); got != "m2" {
		t.Fatalf("number leaf %q, want m2", got)
	}
	if got := b.equationNumberLeaf("p"); got != "" {
		t.Fatalf("a paragraph took a number: %q", got)
	}
}

// The label the document names (decision 214) is the Lbl, whatever its words look like: whole texts, a part of one, or both. An item
// without one has none, and a label with a formula stays in its paragraph.
func TestNamedItemLabelIsLbl(t *testing.T) {
	math := contentItem{Type: "math", Node: "m"}
	for _, test := range []struct {
		content           []contentItem
		spans, characters int
		want              []string
	}{
		{textItems("1984 a novel"), 0, 4, []string{"p#lbl=1984", "p=a novel"}},
		{textItems("Long term", " text"), 1, 0, []string{"p#lbl=Long term", "p= text"}},
		{textItems("Long ", "term. text", " on"), 1, 5, []string{"p#lbl=Long ", "p#lbl=term. ", "p=text", "p= on"}},
		{textItems("Alone"), 1, 0, []string{"p#lbl=Alone"}},
		{[]contentItem{math, {Type: "text", Text: " sum of"}}, 1, 4, []string{"m=", "p= sum of"}},
	} {
		item := node{ID: "i", Type: "list_item", Children: []string{"p"}}
		item.ItemLabel = &struct {
			Spans      int `json:"spans"`
			Characters int `json:"characters"`
		}{test.spans, test.characters}
		b := newBuilder(&document{Root: "l", BlockOrder: []string{"p"}, Nodes: map[string]node{
			"l": {ID: "l", Type: "description_list", Children: []string{"i", "j"}}, "i": item, "m": {ID: "m", Type: "math"},
			"p": {ID: "p", Type: "paragraph", Content: test.content}, "j": {ID: "j", Type: "list_item", Children: []string{"q"}},
			"q": {ID: "q", Type: "paragraph", Content: textItems("- no label")}}})
		list := b.build("l")[0]
		var texts []string
		for _, p := range b.pieces() {
			texts = append(texts, p.leaf+"="+p.text)
		}
		if !slices.Equal(texts, test.want) {
			t.Errorf("pieces %q, want %q", texts, test.want)
		}
		if got := roles(list.kids[1].kids); !slices.Equal(got, []string{"LBody"}) {
			t.Errorf("an item without a label: %v", got)
		}
	}
}

// The words of a label are read apart, as those of a paragraph.
func TestTheWordsOfALabelStandApart(t *testing.T) {
	b := newBuilder(&document{BlockOrder: []string{"p"}, Nodes: map[string]node{"p": {ID: "p", Type: "paragraph", Content: textItems("No b Text")}}})
	b.textLabels["p"] = itemLabel{text: "No b", cut: 5}
	b.leaf("Lbl", "p#lbl")
	tagger := &tagger{builder: b, painted: map[int][]paintedGlyph{1: {{text: "N"}, {text: "o"}, {text: "b"}}},
		binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "p#lbl", {1, 1}: "p#lbl", {1, 2}: "p#lbl"}}}
	if got := tagger.joints(); len(got) != 1 || !got[glyphRef{1, 1}].after {
		t.Fatalf("spaces %v", got)
	}
}

// A title set by hand is one Title around its lines, behind a picture too; a paragraph that is not named stays one.
func TestATitleSetByHandIsOneTitle(t *testing.T) {
	doc := &document{Nodes: map[string]node{
		"t": {ID: "t", Type: "paragraph", Content: textItems("A Study")},
		"u": {ID: "u", Type: "paragraph", Content: textItems("of Things")},
		"a": {ID: "a", Type: "paragraph", Content: textItems("Ada Lovelace")},
	}}
	doc.Frontmatter.Title, doc.Frontmatter.TitleBlocks, doc.Frontmatter.TitleInferred = "A Study of Things", []string{"t", "u"}, true
	b := newBuilder(doc)
	root := &selem{role: "Document", kids: []*selem{{role: "Figure"}, b.leaf("P", "t"), b.leaf("P", "u"), b.leaf("P", "a")}}
	b.markTitle(root)
	if got := roles(root.kids); !slices.Equal(got, []string{"Figure", "Title", "P"}) || !slices.Equal(roles(root.kids[1].kids), []string{"P", "P"}) {
		t.Fatalf("roles %v", got)
	}
	apart := &selem{role: "Document", kids: []*selem{b.leaf("P", "t"), b.leaf("P", "a"), b.leaf("P", "u")}}
	b.markTitle(apart)
	if got := roles(apart.kids); !slices.Equal(got, []string{"P", "P", "P"}) {
		t.Fatalf("lines apart became a title: %v", got)
	}
}

// Two entries with the words of one heading: which of them is another heading's short title cannot be told. Two headings of one name
// have an entry each.
func TestTwoEntriesForOneHeadingReferToNone(t *testing.T) {
	doc := &document{Nodes: map[string]node{}}
	add := func(id, kind, text string) {
		doc.Nodes[id] = node{ID: id, Type: kind, Content: []contentItem{{Type: "text", Text: text}}}
		doc.BlockOrder = append(doc.BlockOrder, id)
	}
	for _, entry := range []string{"Results 2", "Results 3", "Outlook 4", "Notes 5", "Notes 6"} {
		add(entry, "paragraph", entry)
	}
	for id, title := range map[string]string{"h1": "Preliminary results", "h2": "Results", "h3": "Outlook"} {
		add(id, "heading", title)
	}
	add("h4", "heading", "Notes")
	add("h5", "heading", "Notes")
	b, root := newBuilder(doc), &selem{role: "Document"}
	names := map[*selem]string{nil: ""}
	for _, id := range doc.BlockOrder {
		role := "H1"
		if doc.Nodes[id].Type == "paragraph" {
			role = "P"
		}
		b.leaves[id] = &selem{role: role, leaf: id}
		names[b.leaves[id]] = id
		root.kids = append(root.kids, b.leaves[id])
	}
	b.markContents(root)
	got := []string{}
	for _, entry := range root.kids[0].kids {
		got = append(got, names[entry.ref])
	}
	if want := []string{"", "", "h3", "h4", "h5"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}
