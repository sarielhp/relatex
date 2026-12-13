package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// A drawn picture goes to the image node made from its crop, table cells included; two identical
// crops go to their nodes in the order of the nodes' ids.
func TestDrawnPicturesFindTheirImageNodes(t *testing.T) {
	image := func(id, source string) *paperdoc.Span {
		i, s := id, source
		return &paperdoc.Span{Type: "image", ID: &i, Source: &s}
	}
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-b": {Content: []*paperdoc.Span{{Type: "text"}, image("i-2", "rendered/a.pdf")}},
		"n-a": {Content: []*paperdoc.Span{image("i-1", "rendered/a.pdf")}},
		"n-t": {Content: []*paperdoc.Span{{Type: "table_grid", Grid: &paperdoc.Grid{Cells: []*paperdoc.Cell{
			{Content: []*paperdoc.Span{image("i-3", "rendered/b.pdf")}},
		}}}}},
		"n-c": {Content: []*paperdoc.Span{image("i-4", "figs/plot.pdf")}},
	}}
	cropped := map[string][]assets.DrawnPicture{
		"rendered/a.pdf": {{Page: 1, Box: [4]float64{1, 2, 3, 4}}, {Page: 2, Box: [4]float64{5, 6, 7, 8}}},
		"rendered/b.pdf": {{Page: 3, Box: [4]float64{0, 0, 9, 9}}},
	}
	pictures := drawnPictures(document, cropped)
	want := []glyphowner.Picture{{Node: "i-1", Page: 1, Box: [4]float64{1, 2, 3, 4}},
		{Node: "i-2", Page: 2, Box: [4]float64{5, 6, 7, 8}}, {Node: "i-3", Page: 3, Box: [4]float64{0, 0, 9, 9}}}
	if !slices.Equal(pictures, want) {
		t.Fatalf("pictures %+v", pictures)
	}
	if len(cropped["rendered/a.pdf"]) != 2 {
		t.Fatal("the cropped pictures were consumed")
	}
}

// A glyph of a formula belongs to the formula's math node on its page; another glyph to the
// paragraph its flow item went into; a glyph of no flow item to nothing.
func TestOwnerIndexBindsFormulasAndSlots(t *testing.T) {
	node := func(kind, key string) *paperdoc.Node {
		return &paperdoc.Node{Type: kind, Provenance: paperdoc.Provenance{InspectionKey: key}}
	}
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-par": node("paragraph", "b1"), "n-list": node("list_item", "b1"),
		"n-math": node("math", "m1"), "n-head": node("heading", "b2"),
	}}
	retention := []MathOccurrence{{ID: "m1", Formula: 7, Pages: []int64{2}}}
	slots := map[reading.SlotKey]string{{Owner: 3, Slot: 1, Page: 2}: "b1", {Owner: 4, Slot: 2, Page: 2}: "b2"}
	index := newOwnerIndex(document, retention, slots, nil)
	cases := []struct {
		formula, owner, slot int64
		want                 string
	}{{7, 3, 1, "n-math"}, {0, 3, 1, "n-par"}, {0, 4, 2, "n-head"}, {0, 0, 0, ""}, {0, 3, 9, ""}, {8, 4, 2, "n-head"}}
	for _, c := range cases {
		if got := index.owner(2, c.formula, c.owner, c.slot, ""); got != c.want {
			t.Errorf("formula %d owner %d slot %d: %q, want %q", c.formula, c.owner, c.slot, got, c.want)
		}
	}
	page := glyphMapPage{Page: 2}
	page.Glyphs.Text = []string{"x", "y"}
	page.Glyphs.DX, page.Glyphs.DY = []int64{65536 * 72, 0}, []int64{0, 0}
	page.Glyphs.Formula, page.Glyphs.Owner, page.Glyphs.Slot = []int64{7, 0}, []int64{3, 4}, []int64{1, 2}
	page.Glyphs.Flags = []int64{0, unknownPosition}
	if err := index.page(page); err != nil {
		t.Fatal(err)
	}
	got := index.owners.Pages[0]
	if index.owners.Owner(got, 0) != "n-math" || index.owners.Owner(got, 1) != "n-head" || len(got.Unknown) != 1 {
		t.Fatalf("page %+v, leaves %v", got, index.owners.Leaves)
	}
	// "dif-" / "ferent": the hyphen and the broken ligature's post-break f have no flow item.
	leaves := []int{3, 0, 0, 3, 0, 4, 0, 0, 0, 4}
	inheritBroken(leaves, []int64{1, 0, 0, 1, 0, 1, 0, 0, 0, 1}, make([]int64, 10))
	if !slices.Equal(leaves, []int{3, 3, 3, 3, 0, 4, 0, 0, 0, 4}) {
		t.Errorf("broken glyphs %v", leaves)
	}
	if got.X[0] != 71.73 {
		t.Errorf("72 pt is %v bp, want 71.73", got.X[0])
	}
}

// A glyph a picture drew (the glyph map's picture column) is the picture's own text: no document node owns
// it, even when its flow item went into a block (decision 162; an exported TikZ picture is a figure only).
func TestPictureGlyphsTakeNoNode(t *testing.T) {
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-par": {Type: "paragraph", Provenance: paperdoc.Provenance{InspectionKey: "b1"}},
	}}
	slots := map[reading.SlotKey]string{{Owner: 5, Slot: 1, Page: 2}: "b1"}
	page := glyphMapPage{Page: 2}
	page.Glyphs.Text = []string{"x", "y"}
	page.Glyphs.DX, page.Glyphs.DY = []int64{0, 0}, []int64{0, 0}
	page.Glyphs.Formula, page.Glyphs.Owner, page.Glyphs.Slot = []int64{0, 0}, []int64{5, 5}, []int64{1, 1}
	page.Glyphs.Flags, page.Glyphs.Picture = []int64{0, 0}, glyphPictureColumn{0, 3}
	index := newOwnerIndex(document, nil, slots, nil)
	if err := index.page(page); err != nil {
		t.Fatal(err)
	}
	got := index.owners.Pages[0]
	if got.Leaf[0] == 0 || got.Leaf[1] != 0 {
		t.Fatalf("picture glyph leaves %v, want the document's text first and the picture's glyph unowned", got.Leaf)
	}
}

// One glyph can paint several characters: an ellipsis ("…") is three periods to the native checks,
// which read each character of a glyph's text as its own record. The owners' one entry per glyph
// must spell them all, or the alignment looks for a second period the owners have no place for
// (papers/0113 b74, slides/0010 b17).
func TestGlyphTextKeepsCompatibilityExpansion(t *testing.T) {
	page := glyphMapPage{Page: 2}
	page.Glyphs.Text = []string{"…", "ﬁ", "b"}
	page.Glyphs.DX, page.Glyphs.DY = []int64{0, 0, 0}, []int64{0, 0, 0}
	page.Glyphs.Formula, page.Glyphs.Owner, page.Glyphs.Slot = []int64{0, 0, 0}, []int64{1, 1, 1}, []int64{1, 1, 1}
	page.Glyphs.Flags = []int64{0, 0, 0}
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-par": {Type: "paragraph", Provenance: paperdoc.Provenance{InspectionKey: "b1"}},
	}}
	slots := map[reading.SlotKey]string{{Owner: 1, Slot: 1, Page: 2}: "b1"}
	index := newOwnerIndex(document, nil, slots, nil)
	if err := index.page(page); err != nil {
		t.Fatal(err)
	}
	got := index.owners.Pages[0].Text
	if !slices.Equal(got, []string{"...", "fi", "b"}) {
		t.Fatalf("owner glyph texts %q, want the checks' NFKC spelling", got)
	}
}

// A multline line read into another formula's display (papers6/1110) has no node of its own: its
// glyphs belong to the display's math node.
func TestContinuedFormulaGlyphsOwnedByTheDisplay(t *testing.T) {
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-math": {Type: "math", Provenance: paperdoc.Provenance{InspectionKey: "m1"}},
	}}
	retention := []MathOccurrence{{ID: "m1", Formula: 7, Pages: []int64{2}}, {ID: "m2", Formula: 8, Pages: []int64{2}}}
	leads := continuationLeads(ReadingView{MathContinuations: []MathContinuationView{{Occurrence: "m1", Rows: []string{"m2"}}}})
	index := newOwnerIndex(document, retention, map[reading.SlotKey]string{}, leads)
	if got := index.owner(2, 8, 0, 0, ""); got != "n-math" {
		t.Fatalf("continued formula's glyph owned by %q", got)
	}
}

// A \qedsymbol set in math ($\blacksquare$, papers/0101) ships its glyph under its inner math flow candidate,
// while the proof's paragraph carries the symbol item in its own flow candidate: readOwnerHints aliases the
// inner box owner to that paragraph block's symbol slot; a mismatched text or non-qed candidate is not aliased.
func TestQEDMathSymbolOwnedByProofBlock(t *testing.T) {
	records := []OwnerStreamRecord{
		{Kind: "flow_candidate", Owner: 10, Group: "math",
			Items: []OwnerFlowItem{{Type: "text", Text: "■"}}},
		{Kind: "symbol_candidate", Symbol: 1, HasSymbol: true, Name: "qed"},
		{Kind: "flow_candidate", Owner: 11, Group: "hbox",
			Items: []OwnerFlowItem{{Type: "symbol", Symbol: 1, HasSymbol: true, Text: "■"}}},
		{Kind: "flow_candidate", Owner: 12, Group: "paragraph",
			Items: []OwnerFlowItem{{Type: "text", Text: "."}, {Type: "symbol", Symbol: 1, HasSymbol: true, Text: "■"}}},
		{Kind: "flow_candidate", Owner: 20, Group: "math",
			Items: []OwnerFlowItem{{Type: "text", Text: "x"}}},
		{Kind: "symbol_candidate", Symbol: 2, HasSymbol: true, Name: "qed"},
		{Kind: "flow_candidate", Owner: 21, Group: "paragraph",
			Items: []OwnerFlowItem{{Type: "symbol", Symbol: 2, HasSymbol: true, Text: "■"}}},
	}
	hints := readOwnerHints(records)
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-proof": {Type: "paragraph", Provenance: paperdoc.Provenance{InspectionKey: "b1"}},
	}}
	slots := map[reading.SlotKey]string{{Owner: 12, Slot: 2, Page: 3}: "b1"}
	index := newOwnerIndex(document, nil, slots, nil)
	index.qedAliases = hints.qedAliases
	if got := index.owner(3, 0, 10, 1, ""); got != "n-proof" {
		t.Fatalf("qed symbol glyph owned by %q, want n-proof", got)
	}
	if got := index.owner(3, 0, 20, 1, ""); got != "" {
		t.Fatalf("mismatched qed text owned by %q, want empty", got)
	}
	if got := index.owner(4, 0, 10, 1, ""); got != "" {
		t.Fatalf("qed symbol on unshipped page owned by %q, want empty", got)
	}
}

// A \footnote call TeX set inside a display formula (papers6/1440): the mark glyph carries the
// formula's id and the display flow's last math item (note_mark), but the MathML drops the mark
// and the host display_math block prints it as a note_reference (decision 105: a formula glyph
// belongs to its math node, a note call inside one belongs to its flow item's block). Ordinary
// formula items of the same flow keep the math node.
func TestNoteCallInFormulaOwnedByHostBlock(t *testing.T) {
	items := make([]OwnerFlowItem, 59)
	for at := range items[:58] {
		items[at] = OwnerFlowItem{Type: "math"}
	}
	items[58] = OwnerFlowItem{Type: "math", NoteMark: 3, HasNoteMark: true}
	hints := readOwnerHints([]OwnerStreamRecord{{Kind: "flow_candidate", Owner: 211, Group: "math", Items: items}})
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-disp": {Type: "display_math", Provenance: paperdoc.Provenance{InspectionKey: "b20"}},
		"n-math": {Type: "math", Provenance: paperdoc.Provenance{InspectionKey: "m57"}},
	}}
	retention := []MathOccurrence{{ID: "m57", Formula: 69, Pages: []int64{3}}}
	slots := map[reading.SlotKey]string{{Owner: 211, Slot: 58, Page: 3}: "b20", {Owner: 211, Slot: 59, Page: 3}: "b20"}
	index := newOwnerIndex(document, retention, slots, nil)
	index.noteCalls = hints.noteCalls
	if got := index.owner(3, 69, 211, 58, ""); got != "n-math" {
		t.Fatalf("formula glyph owned by %q, want n-math", got)
	}
	if got := index.owner(3, 69, 211, 59, ""); got != "n-disp" {
		t.Fatalf("note call glyph owned by %q, want n-disp", got)
	}
	if got := index.owner(4, 69, 211, 59, ""); got != "" {
		t.Fatalf("note call on an unshipped page owned by %q, want empty", got)
	}
}

// "ef-" / "ficient" across a page break: the fi ligature keeps the first page's slot of its flow item, so it has
// no node, while the glyphs after it do (papers3/0716).
func TestPageBreakLigatureTakesTheWordsNode(t *testing.T) {
	page := glyphowner.Page{Text: []string{"fi", "c", "i"}, Leaf: []int{0, 2, 2}}
	inheritPageBreakLigature(page, []int64{4, 4, 4}, make([]int64, 3))
	if !slices.Equal(page.Leaf, []int{2, 2, 2}) {
		t.Errorf("leaves %v", page.Leaf)
	}
	other := glyphowner.Page{Text: []string{"fi", "c", "ff"}, Leaf: []int{0, 2, 0}}
	inheritPageBreakLigature(other, []int64{4, 5, 0}, make([]int64, 3))
	if !slices.Equal(other.Leaf, []int{0, 2, 0}) {
		t.Errorf("another flow item's neighbour was taken: %v", other.Leaf)
	}
}
