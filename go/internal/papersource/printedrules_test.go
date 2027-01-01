package papersource

import (
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

func ptSP(bp float64) int64 { return int64(math.Round(bp * 65536 * 72.27 / 72.0)) }

type synthGlyph struct {
	x, y      float64
	w, h, d   float64
	owner     int64
	slot      int64
	boxEntity int64
	picture   int64
	flags     int64
}

func makeGlyphPage(pageNum int, items []synthGlyph, images [][]int64) glyphMapPage {
	var page glyphMapPage
	page.Page = pageNum
	page.Images = images
	page.Metrics = map[string][]int64{}
	var px, py int64
	for i, it := range items {
		sx, sy := ptSP(it.x), ptSP(it.y)
		page.Glyphs.Text = append(page.Glyphs.Text, "x")
		page.Glyphs.DX = append(page.Glyphs.DX, sx-px)
		page.Glyphs.DY = append(page.Glyphs.DY, sy-py)
		px, py = sx, sy
		page.Glyphs.Formula = append(page.Glyphs.Formula, 0)
		page.Glyphs.Owner = append(page.Glyphs.Owner, it.owner)
		page.Glyphs.Slot = append(page.Glyphs.Slot, it.slot)
		page.Glyphs.Flags = append(page.Glyphs.Flags, it.flags)
		page.Glyphs.Font = append(page.Glyphs.Font, 1)
		page.Glyphs.Char = append(page.Glyphs.Char, int64(i+1))
		page.Glyphs.BoxEntity = append(page.Glyphs.BoxEntity, it.boxEntity)
		page.Glyphs.Picture = append(page.Glyphs.Picture, it.picture)
		page.Metrics["1:"+string(rune('0'))] = nil
		key := "1:" + itoaInt(i+1)
		page.Metrics[key] = []int64{ptSP(it.w), ptSP(it.h), ptSP(it.d)}
	}
	delete(page.Metrics, "1:0")
	return page
}

func itoaInt(n int) string {
	if n == 0 {
		return "0"
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func ruleTextNode(id, key, kind string) *paperdoc.Node {
	txt := "Sample text"
	return &paperdoc.Node{
		ID: id, Type: kind,
		Provenance: paperdoc.Provenance{InspectionKey: key, SourceHint: "unavailable"},
		Content:    []*paperdoc.Span{{Type: "text", Text: &txt}},
	}
}

func TestApplyPrintedRulesPositiveAndExclusions(t *testing.T) {
	doc := &paperdoc.Document{
		Root: "root",
		Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"b1", "b2", "sec", "flt"}},
			"b1":   ruleTextNode("b1", "k1", "paragraph"),
			"b2":   ruleTextNode("b2", "k2", "paragraph"),
			"sec":  {ID: "sec", Type: "section", Children: []string{"h1", "b3", "b4", "b5"}},
			"h1":   ruleTextNode("h1", "kh1", "heading"),
			"b3":   ruleTextNode("b3", "k3", "paragraph"),
			"b4":   ruleTextNode("b4", "k4", "paragraph"),
			"b5":   ruleTextNode("b5", "k5", "paragraph"),
			"flt":  {ID: "flt", Type: "figure_float", Children: []string{"bf"}},
			"bf":   ruleTextNode("bf", "kf", "paragraph"),
			"note": {ID: "note", Type: "note", Children: []string{"bn"}},
			"bn":   ruleTextNode("bn", "kn", "paragraph"),
		},
		MainBlockOrder: []string{"b1", "b2", "h1", "b3", "b4", "b5", "bf"},
		NoteOrder:      []string{"note"},
	}
	slots := map[reading.SlotKey]string{
		{Owner: 1, Slot: 1, Page: 1}: "k1",
		{Owner: 2, Slot: 1, Page: 1}: "k2",
		{Owner: 3, Slot: 1, Page: 1}: "kh1",
		{Owner: 4, Slot: 1, Page: 1}: "k3",
		{Owner: 5, Slot: 1, Page: 1}: "k4",
		{Owner: 6, Slot: 1, Page: 1}: "k5",
		{Owner: 7, Slot: 1, Page: 1}: "kf",
		{Owner: 8, Slot: 1, Page: 1}: "kn",
		{Owner: 6, Slot: 2, Page: 2}: "k5",
	}
	entities := []printtree.Entity{
		{ID: 10, Type: "table"},
		{ID: 11, Parent: 10, Type: "cell"},
		{ID: 12, Type: "note"},
		{ID: 13, Type: "furniture"},
	}
	// Column: x = 100..440 (width 340 bp).
	p1 := makeGlyphPage(1, []synthGlyph{
		// Running head (furniture)
		{x: 100, y: 40, w: 340, h: 7, d: 2, owner: 0, slot: 0, boxEntity: 13},
		// b1 at y=100 -> full-width rule at y=120 -> b2 at y=140
		{x: 100, y: 100, w: 340, h: 7, d: 2, owner: 1, slot: 1},
		{x: 100, y: 140, w: 340, h: 7, d: 2, owner: 2, slot: 1},
		// Short centred rule at y=160 between b2 and h1 (y=180)
		{x: 100, y: 180, w: 120, h: 8, d: 2, owner: 3, slot: 1},
		// Left rule at y=200 between h1 and b3 (y=220)
		{x: 100, y: 220, w: 340, h: 7, d: 2, owner: 4, slot: 1},
		// Underline within 3pt of b3 (y=222) and glyph-on-height rule at y=218 -> both rejected
		// Table glyph at y=245 between b3 and b4 (y=280) -> table rule at y=258 rejected
		{x: 100, y: 245, w: 200, h: 7, d: 2, owner: 4, slot: 1, boxEntity: 11},
		{x: 100, y: 280, w: 340, h: 7, d: 2, owner: 5, slot: 1},
		// Rule at y=300 inside an image box -> rejected; b5 at y=320
		{x: 100, y: 320, w: 340, h: 7, d: 2, owner: 6, slot: 1},
		// Rule at y=340 before float block bf (y=360) -> rejected (float container)
		{x: 100, y: 360, w: 340, h: 7, d: 2, owner: 7, slot: 1},
		// Footnote rule at y=650 above note bn (y=670) -> rejected
		{x: 100, y: 670, w: 120, h: 7, d: 2, owner: 8, slot: 1, boxEntity: 12},
	}, [][]int64{{ptSP(95), ptSP(295), ptSP(445), ptSP(305)}})

	p2 := makeGlyphPage(2, []synthGlyph{
		{x: 100, y: 40, w: 340, h: 7, d: 2, owner: 0, slot: 0, boxEntity: 13},
		{x: 100, y: 100, w: 340, h: 7, d: 2, owner: 6, slot: 2},
	}, nil)

	rules := map[int64][]pdfpaint.HorizontalRule{
		1: {
			{Left: 100, Top: 50, Right: 440, Bottom: 50.4},   // repeating running head rule -> rejected
			{Left: 100, Top: 120, Right: 440, Bottom: 120.4}, // ACCEPT on b1 (width 1.0, center)
			{Left: 210, Top: 160, Right: 330, Bottom: 160.5}, // ACCEPT on b2 (centred short)
			{Left: 100, Top: 200, Right: 270, Bottom: 200.8}, // ACCEPT on h1 (left 0.5)
			{Left: 100, Top: 218, Right: 440, Bottom: 218.4}, // glyph on height -> rejected
			{Left: 100, Top: 223, Right: 200, Bottom: 223.4}, // within 3pt underline -> rejected
			{Left: 100, Top: 258, Right: 300, Bottom: 258.4}, // table cell above -> rejected
			{Left: 100, Top: 300, Right: 440, Bottom: 300.4}, // overlaps image -> rejected
			{Left: 100, Top: 340, Right: 440, Bottom: 340.4}, // float block below -> rejected
			{Left: 100, Top: 650, Right: 240, Bottom: 650.4}, // footnote below -> rejected
		},
		2: {
			{Left: 100, Top: 50, Right: 440, Bottom: 50.4}, // repeats running head rule on p2
		},
	}

	index := newOwnerIndex(doc, nil, slots, nil)
	applyPrintedRules(doc, []glyphMapPage{p1, p2}, rules, index, entities)

	if r := doc.Nodes["b1"].RuleAfter; r == nil || r.Width != 1 || r.Align != "center" || r.ThicknessPt != 0.4 {
		t.Fatalf("b1.RuleAfter = %+v, want width=1 center 0.4pt", r)
	}
	if r := doc.Nodes["b2"].RuleAfter; r == nil || math.Abs(r.Width-120.0/340.0) > 0.002 || r.Align != "center" || r.ThicknessPt != 0.5 {
		t.Fatalf("b2.RuleAfter = %+v, want ~0.3529 center 0.5pt", r)
	}
	if r := doc.Nodes["h1"].RuleAfter; r == nil || r.Width != 0.5 || r.Align != "left" || r.ThicknessPt != 0.8 {
		t.Fatalf("h1.RuleAfter = %+v, want 0.5 left 0.8pt", r)
	}
	for _, id := range []string{"b3", "b4", "b5", "bf", "bn"} {
		if r := doc.Nodes[id].RuleAfter; r != nil {
			t.Errorf("unexpected RuleAfter on %s: %+v", id, r)
		}
	}
}

// A rule at the same height on two pages is one of their heads, unless text is printed above it and below it.
func TestARuleAtTheSameHeightOnTwoPages(t *testing.T) {
	rule := pdfpaint.HorizontalRule{Left: 100, Top: 120, Right: 440, Bottom: 120.4}
	above, below := placedGlyph{box: [4]float64{100, 95, 200, 105}}, placedGlyph{box: [4]float64{100, 135, 200, 145}}
	head, column := above, above
	head.excluded, column.box = true, [4]float64{450, 95, 550, 105}
	for name, test := range map[string]struct {
		glyphs []placedGlyph
		want   bool
	}{
		"between two blocks":      {[]placedGlyph{above, below}, true},
		"under a running head":    {[]placedGlyph{head, below}, false},
		"beside another column":   {[]placedGlyph{column, below}, false},
		"over the foot of a page": {[]placedGlyph{above}, false},
	} {
		data := rulePageData{glyphs: test.glyphs}
		if got := data.amongText(rule); got != test.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestApplyPrintedRulesTwoColumns(t *testing.T) {
	doc := &paperdoc.Document{
		Root: "root",
		Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"b1", "b2", "b3"}},
			"b1":   ruleTextNode("b1", "k1", "paragraph"),
			"b2":   ruleTextNode("b2", "k2", "paragraph"),
			"b3":   ruleTextNode("b3", "k3", "paragraph"),
		},
		MainBlockOrder: []string{"b1", "b2", "b3"},
	}
	slots := map[reading.SlotKey]string{
		{Owner: 1, Slot: 1, Page: 1}: "k1",
		{Owner: 2, Slot: 1, Page: 1}: "k2",
		{Owner: 3, Slot: 1, Page: 1}: "k3",
	}
	// Build >= 5 full lines in left col [72..292] and right col [312..532] so TextColumns detects both columns.
	var items []synthGlyph
	for i := range 6 {
		items = append(items, synthGlyph{x: 72, y: float64(100 + i*12), w: 220, h: 7, d: 2, owner: 1, slot: 1, flags: lineEnd})
	}
	// b2 starts at y=200 in left column; right column has b3 text right at y=180 (same y as the rule in left col!)
	items = append(items,
		synthGlyph{x: 72, y: 200, w: 220, h: 7, d: 2, owner: 2, slot: 1, flags: lineEnd},
		synthGlyph{x: 312, y: 180, w: 220, h: 7, d: 2, owner: 3, slot: 1, flags: lineEnd},
	)
	for i := range 6 {
		items = append(items, synthGlyph{x: 312, y: float64(100 + i*12), w: 220, h: 7, d: 2, owner: 3, slot: 1, flags: lineEnd})
	}
	p1 := makeGlyphPage(1, items, nil)
	rules := map[int64][]pdfpaint.HorizontalRule{
		// Centred 80bp rule in left column [72..292] at y=180 (while right column has text at y=180!)
		1: {{Left: 142, Top: 180, Right: 222, Bottom: 180.4}},
	}
	applyPrintedRules(doc, []glyphMapPage{p1}, rules, newOwnerIndex(doc, nil, slots, nil), nil)
	r := doc.Nodes["b1"].RuleAfter
	if r == nil || r.Align != "center" || math.Abs(r.Width-80.0/220.0) > 0.002 {
		t.Fatalf("two-column b1.RuleAfter = %+v, want centred ~0.3636", r)
	}
}

// A short rule at the top of a column or page, under the page number, stands between the block below it and the one that ended in the
// column or page before; a rule as wide as the column, or one under a line of a block nobody reads, does not.
func TestApplyPrintedRulesAtTheTopOfAColumn(t *testing.T) {
	for name, test := range map[string]struct {
		rule   pdfpaint.HorizontalRule
		entity int64
		want   bool
	}{
		"short, in the middle": {pdfpaint.HorizontalRule{Left: 382, Top: 60, Right: 462, Bottom: 60.4}, 1, true},
		"across the column":    {pdfpaint.HorizontalRule{Left: 312, Top: 60, Right: 532, Bottom: 60.4}, 1, false},
		"at the left":          {pdfpaint.HorizontalRule{Left: 312, Top: 60, Right: 392, Bottom: 60.4}, 1, false},
		"under a float":        {pdfpaint.HorizontalRule{Left: 382, Top: 60, Right: 462, Bottom: 60.4}, 2, false},
	} {
		doc := &paperdoc.Document{Root: "root", MainBlockOrder: []string{"b1", "b2"}, Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"b1", "b2"}},
			"b1":   ruleTextNode("b1", "k1", "paragraph"), "b2": ruleTextNode("b2", "k2", "paragraph")}}
		slots := map[reading.SlotKey]string{{Owner: 1, Slot: 1, Page: 1}: "k1", {Owner: 2, Slot: 1, Page: 1}: "k2"}
		items := []synthGlyph{{x: 520, y: 40, w: 6, h: 7, owner: 9, slot: 1, boxEntity: test.entity, flags: lineEnd}}
		for i := range 6 {
			items = append(items, synthGlyph{x: 72, y: float64(80 + i*12), w: 220, h: 7, d: 2, owner: 1, slot: 1, flags: lineEnd},
				synthGlyph{x: 312, y: float64(90 + i*12), w: 220, h: 7, d: 2, owner: 2, slot: 1, flags: lineEnd})
		}
		entities := []printtree.Entity{{ID: 1, Type: "furniture"}, {ID: 2, Type: "float"}}
		applyPrintedRules(doc, []glyphMapPage{makeGlyphPage(1, items, nil)}, map[int64][]pdfpaint.HorizontalRule{1: {test.rule}},
			newOwnerIndex(doc, nil, slots, nil), entities)
		if got := doc.Nodes["b1"].RuleAfter; (got != nil) != test.want || got != nil && got.Align != "center" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// The rule before the references stands behind a float that the document has between the text and the references and that is printed on
// another page.
func TestApplyPrintedRulesBehindAFloat(t *testing.T) {
	doc := &paperdoc.Document{Root: "root", MainBlockOrder: []string{"b1", "words", "b2"}, Nodes: map[string]*paperdoc.Node{
		"root":    {ID: "root", Type: "document", Children: []string{"b1", "float", "b2"}},
		"float":   {ID: "float", Type: "figure_float", Children: []string{"caption"}},
		"caption": {ID: "caption", Type: "float_caption", Children: []string{"words"}},
		"b1":      ruleTextNode("b1", "k1", "paragraph"), "words": ruleTextNode("words", "k3", "paragraph"),
		"b2": ruleTextNode("b2", "k2", "paragraph")}}
	slots := map[reading.SlotKey]string{{Owner: 1, Slot: 1, Page: 1}: "k1", {Owner: 2, Slot: 1, Page: 1}: "k2"}
	var items []synthGlyph
	for i := range 6 {
		items = append(items, synthGlyph{x: 72, y: float64(80 + i*12), w: 220, h: 7, d: 2, owner: 1, slot: 1, flags: lineEnd},
			synthGlyph{x: 72, y: float64(180 + i*12), w: 220, h: 7, d: 2, owner: 2, slot: 1, flags: lineEnd})
	}
	rule := pdfpaint.HorizontalRule{Left: 142, Top: 160, Right: 222, Bottom: 160.4}
	applyPrintedRules(doc, []glyphMapPage{makeGlyphPage(1, items, nil)}, map[int64][]pdfpaint.HorizontalRule{1: {rule}},
		newOwnerIndex(doc, nil, slots, nil), nil)
	if doc.Nodes["float"].RuleAfter == nil || doc.Nodes["b1"].RuleAfter != nil {
		t.Errorf("float %+v, text %+v", doc.Nodes["float"].RuleAfter, doc.Nodes["b1"].RuleAfter)
	}
}

func TestTheColumnOfIndentedLines(t *testing.T) {
	info := &ruleDocInfo{columns: []reading.Extent{{Left: 54, Right: 299}, {Left: 54, Right: 562}, {Left: 317, Right: 562}, {Left: 327, Right: 562}}}
	for _, left := range []float64{317, 327} {
		if got := info.withoutIndent(reading.Extent{Left: left, Right: 562}); got.Left != 317 {
			t.Errorf("%v: %v", left, got)
		}
	}
}
