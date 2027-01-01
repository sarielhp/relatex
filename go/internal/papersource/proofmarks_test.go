package papersource

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestIsFilledRuleQED(t *testing.T) {
	cases := []struct {
		name string
		item OwnerFlowItem
		want bool
	}{
		{"square single rule", OwnerFlowItem{Type: "symbol", Box: &ownerSymbolBox{Width: 383385, Height: 383385, Rules: 1}}, true},
		{"nearly square single rule", OwnerFlowItem{Type: "symbol", Box: &ownerSymbolBox{Width: 400000, Height: 500000, Rules: 1}}, true},
		{"four-rule open box", OwnerFlowItem{Type: "symbol", Box: &ownerSymbolBox{Width: 383385, Height: 383385, Rules: 4}}, false},
		{"thin horizontal bar", OwnerFlowItem{Type: "symbol", Box: &ownerSymbolBox{Width: 655360, Height: 26214, Rules: 1}}, false},
		{"glyph symbol with text", OwnerFlowItem{Type: "symbol", Text: "■", Box: &ownerSymbolBox{Width: 500000, Height: 440000, Rules: 0}}, false},
		{"non-symbol item", OwnerFlowItem{Type: "text", Box: &ownerSymbolBox{Width: 383385, Height: 383385, Rules: 1}}, false},
	}
	for _, tc := range cases {
		if got := isFilledRuleQED(tc.item); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestRecordQEDMarks(t *testing.T) {
	qedName, openName := "qed", "qed_open_square"
	src := &Source{ownerHints: readOwnerHints([]OwnerStreamRecord{
		{Kind: "symbol_candidate", Symbol: 1, HasSymbol: true, Name: "qed"},
		{Kind: "flow_candidate", Owner: 10, Items: []OwnerFlowItem{
			{Type: "text", Text: "Done."},
			{Type: "symbol", Symbol: 1, HasSymbol: true, Box: &ownerSymbolBox{Width: 383385, Height: 383385, Rules: 1}},
		}},
		{Kind: "symbol_candidate", Symbol: 2, HasSymbol: true, Name: "qed"},
		{Kind: "flow_candidate", Owner: 20, Items: []OwnerFlowItem{
			{Type: "symbol", Symbol: 2, HasSymbol: true, Box: &ownerSymbolBox{Width: 383385, Height: 383385, Rules: 4}},
		}},
	})}
	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"pf-filled": {ID: "pf-filled", Type: "proof", Children: []string{"p-filled"}},
		"p-filled":  {ID: "p-filled", Type: "paragraph", Content: []*paperdoc.Span{{Type: "symbol", Name: &qedName}}, Extra: map[string]any{"provenance": map[string]any{"flow": []any{[]any{int64(10), int64(1), int64(2)}}}}},
		"pf-hollow": {ID: "pf-hollow", Type: "proof", Children: []string{"p-hollow"}},
		"p-hollow":  {ID: "p-hollow", Type: "paragraph", Content: []*paperdoc.Span{{Type: "symbol", Name: &qedName}}, Extra: map[string]any{"provenance": map[string]any{"flow": []any{[]any{int64(20), int64(1), int64(1)}}}}},
		"pf-open":   {ID: "pf-open", Type: "proof", Children: []string{"p-open"}},
		"p-open":    {ID: "p-open", Type: "paragraph", Content: []*paperdoc.Span{{Type: "symbol", Name: &openName}}, Extra: map[string]any{"provenance": map[string]any{"flow": []any{[]any{int64(10), int64(1), int64(2)}}}}},
	}}
	src.recordQEDMarks(doc)
	if got := doc.Nodes["pf-filled"].Semantics; got == nil || got.Extra["qed_filled"] != true {
		t.Fatalf("expected pf-filled qed_filled=true, got %+v", got)
	}
	if doc.Nodes["pf-hollow"].Semantics != nil || doc.Nodes["pf-open"].Semantics != nil {
		t.Fatalf("unexpected qed_filled on hollow/open proof")
	}
}

func TestHeadingBreakReader(t *testing.T) {
	proofHead, p1, p1Body, p2, p2Body, combined := "Proof.", " Proof.", " Proof of 1) We prove.", " Proof.", " By induction.", "Proof. Next line."
	pt := int64(65536)
	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"pf1": {ID: "pf1", Type: "proof", Children: []string{"b1"}, Semantics: &paperdoc.Semantics{Kind: new("proof"), PrintedHead: &proofHead}},
		"b1":  {ID: "b1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &p1}, {Type: "text", Text: &p1Body}}},
		"pf2": {ID: "pf2", Type: "proof", Children: []string{"b2"}, Semantics: &paperdoc.Semantics{Kind: new("proof"), PrintedHead: &proofHead}},
		"b2":  {ID: "b2", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &p2}, {Type: "text", Text: &p2Body}}},
		"pf3": {ID: "pf3", Type: "proof", Children: []string{"b3"}, Semantics: &paperdoc.Semantics{Kind: new("proof"), PrintedHead: &proofHead}},
		"b3":  {ID: "b3", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &combined}}},
	}}
	index := newOwnerIndex(doc, nil, map[reading.SlotKey]string{
		{Owner: 1, Slot: 1, Page: 1}: "b1", {Owner: 1, Slot: 2, Page: 1}: "b1",
		{Owner: 2, Slot: 1, Page: 1}: "b2", {Owner: 2, Slot: 2, Page: 1}: "b2",
		{Owner: 3, Slot: 1, Page: 1}: "b3", {Owner: 3, Slot: 2, Page: 1}: "b3",
	}, nil)
	index.nodes["b1"], index.nodes["b2"], index.nodes["b3"] = "b1", "b2", "b3"
	var page glyphMapPage
	page.Page, page.Metrics = 1, map[string][]int64{}
	page.Fonts = map[string]struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}{"1": {Name: "Test", Size: 655360}}
	for i, g := range [][7]any{
		{"Proof.", 100 * pt, 100 * pt, int64(1), int64(1), int64(5), 28 * pt},
		{"Proof", int64(0), 14 * pt, int64(1), int64(2), int64(1), 26 * pt},
		{"Proof.", int64(0), 20 * pt, int64(2), int64(1), int64(1), 28 * pt},
		{"By", 32 * pt, int64(0), int64(2), int64(2), int64(5), 12 * pt},
		{"Proof.", -32 * pt, 20 * pt, int64(3), int64(1), int64(5), 28 * pt},
		{"Next", int64(0), 14 * pt, int64(3), int64(2), int64(1), 22 * pt},
	} {
		ch := int64(i + 1)
		page.Glyphs.Text = append(page.Glyphs.Text, g[0].(string))
		page.Glyphs.DX = append(page.Glyphs.DX, g[1].(int64))
		page.Glyphs.DY = append(page.Glyphs.DY, g[2].(int64))
		page.Glyphs.EX = append(page.Glyphs.EX, 0)
		page.Glyphs.Formula = append(page.Glyphs.Formula, 0)
		page.Glyphs.Owner = append(page.Glyphs.Owner, g[3].(int64))
		page.Glyphs.Slot = append(page.Glyphs.Slot, g[4].(int64))
		page.Glyphs.Flags = append(page.Glyphs.Flags, g[5].(int64))
		page.Glyphs.Font = append(page.Glyphs.Font, 1)
		page.Glyphs.Char = append(page.Glyphs.Char, ch)
		page.Metrics[fmt.Sprintf("1:%d", ch)] = []int64{g[6].(int64), 400000, 0}
	}
	reader := newHeadingBreakReader(doc, index)
	reader.page(page)
	reader.apply([]reading.Extent{{Left: 100, Right: 460}})
	hasBreak := func(n *paperdoc.Node) bool {
		return slices.ContainsFunc(n.Content, func(s *paperdoc.Span) bool { return s.LineBreak })
	}
	if !hasBreak(doc.Nodes["b1"]) || *doc.Nodes["b1"].Content[2].Text != "Proof of 1) We prove." {
		t.Fatalf("unexpected b1: %+v", doc.Nodes["b1"].Content)
	}
	if hasBreak(doc.Nodes["b2"]) {
		t.Fatalf("did not expect break in run-in b2")
	}
	if !hasBreak(doc.Nodes["b3"]) || *doc.Nodes["b3"].Content[0].Text != "Proof." || *doc.Nodes["b3"].Content[2].Text != "Next line." {
		t.Fatalf("unexpected b3: %+v", doc.Nodes["b3"].Content)
	}
}
