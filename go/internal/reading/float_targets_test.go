package reading

import (
	"slices"
	"testing"
)

func floatContext() map[string]any {
	return map[string]any{"kind": "float", "type": "context", "entity": int64(1), "seq": int64(10)}
}

// An algorithm float: its caption context (entity 2) prints "Algorithm 1", its lines (entity 1)
// open with their numbers.
func algorithmEvidence() *Evidence {
	return testEvidence([]map[string]any{floatContext(), captionContext(2, 1, 11)}, []*Block{
		textBlock("cap", "paragraph", int64(2), "Algorithm 1: Reduction"),
		textBlock("l1", "paragraph", int64(1), "1 if small then"),
		textBlock("l2", "paragraph", int64(1), "2 compute by brute force"),
		textBlock("l12", "paragraph", int64(1), "12: end while"),
	})
}

func TestAlgorithmLineLabelNamesItsLine(t *testing.T) {
	e := algorithmEvidence()
	cases := map[string]struct {
		number string
		want   []string
	}{
		"an algorithm2e line":               {"2", []string{"l2"}},
		"an algorithmicx line":              {"12", []string{"l12"}},
		"the caption's own number keeps it": {"1", []string{"cap"}},
		"no line prints the number":         {"7", []string{"cap"}},
	}
	for name, test := range cases {
		label := &LabelRecord{Name: "step", Number: test.number, Counter: "algocf", Entity: int64(1),
			TargetEntity: int64(2), Seq: int64(20)}
		if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, test.want) {
			t.Errorf("%s: blocks %v, want %v", name, got, test.want)
		}
	}
}

// A \label after the subtables records the last subcaption; the float's own caption prints its number.
func TestFloatLabelAfterSubcaptionsNamesTheFloatCaption(t *testing.T) {
	recs := []map[string]any{floatContext(), captionContext(2, 1, 11), captionContext(3, 1, 12), captionContext(4, 1, 13)}
	e := testEvidence(recs, []*Block{
		textBlock("main", "paragraph", int64(2), "Table III: Matching results"),
		textBlock("a", "paragraph", int64(3), "(a) Trigram"),
		textBlock("c", "paragraph", int64(4), "(c) Unigrams"),
	})
	label := &LabelRecord{Name: "table:ngram", Number: "III", Counter: "table", Entity: int64(1),
		TargetEntity: int64(4), Seq: int64(20)}
	if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{"main"}) {
		t.Errorf("blocks %v, want the float caption", got)
	}
	// A label outside any observed float keeps its recorded target.
	e.input = testInput(recs[1:])
	if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{"c"}) {
		t.Errorf("blocks %v, want the recorded caption", got)
	}
}

// subfig sets a \subfloat's picture, and the \label in it, before its subcaption: the label
// records the previous subcaption and names the block opening with its own mark.
func TestSubfloatLabelBeforeItsCaptionNamesItsMark(t *testing.T) {
	e := testEvidence([]map[string]any{floatContext(), captionContext(2, 1, 11), captionContext(3, 1, 13)}, []*Block{
		textBlock("a", "paragraph", int64(2), "(a) DR"),
		textBlock("b", "paragraph", int64(3), "(b) LI"),
	})
	label := &LabelRecord{Name: "diagram-b", Number: "1b", Counter: "subfigure", Entity: int64(1),
		TargetEntity: int64(2), Seq: int64(12)}
	if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{"b"}) {
		t.Errorf("blocks %v, want the block printing (b)", got)
	}
}

// The mark of a subfigure is the letter at the end of its number, whatever part of a section or an appendix stands before it.
func TestSubfloatOpening(t *testing.T) {
	cases := map[string]string{"1b": "(b)", "1(b)": "(b)", "IIIc": "(c)", "1.1b": "(b)", "A.1b": "(b)", "S1b": "(b)", "A1(b)": "(b)",
		"2.3.4d": "(d)", "1B": "(B)", "1": "", "1.1": "", "A.1": "", "IV": "", "A": "", "Ab": "", "12ab": ""}
	for number, want := range cases {
		if got := subfloatOpening(number); got != want {
			t.Errorf("%s: %q, want %q", number, got, want)
		}
	}
}

// A longtable's \label records the previous float's caption as its target; its own caption row
// carries the label's anchor, and the block holding that cell prints the number.
func TestLongtableLabelNamesItsCaptionRow(t *testing.T) {
	cell := &Span{Type: "text", Text: "Table 6: All features", HasText: true}
	grid := &Block{ID: "grid", Type: "paragraph", Entity: int64(5), Content: []*Span{cell}}
	e := testEvidence([]map[string]any{
		captionContext(4, 3, 10),
		{"kind": "rich_table", "type": "caption", "source": "native-array-cells", "anchor": "table.6",
			"cell": int64(9), "seq": int64(30)},
	}, []*Block{textBlock("prev", "paragraph", int64(4), "Table 5: Pareto front"), grid})
	e.origins[cell] = &SpanOrigin{Cell: int64(9), HasCell: true}
	label := &LabelRecord{Name: "tab:feature_list", Number: "6", Counter: "table", Anchor: "table.6", Entity: int64(5),
		TargetEntity: int64(4), Seq: int64(31)}
	if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{"grid"}) {
		t.Errorf("blocks %v, want the caption row's block", got)
	}
}

// subfig's \subfloat[] sets an empty subcaption: only the mark "(a)" prints under each picture,
// and the pictures share blocks (papers6/1147: "(a)" alone, "(b)" and "(c)" side by side). A
// subfigure label names the one block holding its own mark as a text of its own.
func TestEmptySubfloatLabelNamesTheBlockHoldingItsMark(t *testing.T) {
	picture := &Span{Type: "image"}
	block := func(id string, spans ...*Span) *Block {
		return &Block{ID: id, Type: "paragraph", Entity: int64(4), Content: spans}
	}
	text := func(value string) *Span { return &Span{Type: "text", Text: value, HasText: true} }
	e := testEvidence(nil, []*Block{
		block("a", picture, text(" (a)")),
		block("bc", text(" "), picture, text(" (b)"), text(" "), picture, text(" (c)")),
		block("d", picture, text(" (d) a picture")),
	})
	cases := map[string][]string{"1a": {"a"}, "1b": {"bc"}, "1c": {"bc"}, "1d": {}, "1e": {}, "1": {}}
	for number, want := range cases {
		label := &LabelRecord{Name: "fig:" + number, Number: number, Counter: "subfigure", Entity: int64(4)}
		if got := blockIDs(e.ownSubfigureBlocks(label)); !slices.Equal(got, want) {
			t.Errorf("%s: blocks %v, want %v", number, got, want)
		}
	}
	label := &LabelRecord{Name: "fig:x", Number: "1a", Counter: "figure", Entity: int64(4)}
	if got := e.ownSubfigureBlocks(label); len(got) != 0 {
		t.Errorf("a figure label is no subfigure's: %v", blockIDs(got))
	}
}

// One float with two minipages of subfloats holds two blocks opening with "(a)" and two with "(b)" (papers2/0520): the
// label of the second row's (b), set in its body before its subcaption, names the next caption of the float, not the
// first row's (b).
func TestSubfloatLabelInASecondRowNamesItsOwnMark(t *testing.T) {
	e := testEvidence([]map[string]any{floatContext(), figureCaption(2, 11), figureCaption(3, 13), figureCaption(4, 21), figureCaption(5, 23)}, []*Block{
		textBlock("a1", "paragraph", int64(2), "(a)"),
		textBlock("b1", "paragraph", int64(3), "(b)"),
		textBlock("a2", "paragraph", int64(4), "(a)"),
		textBlock("b2", "paragraph", int64(5), "(b)"),
	})
	for _, test := range []struct {
		target, seq int64
		want        string
	}{{2, 12, "b1"}, {4, 22, "b2"}} {
		label := &LabelRecord{Name: "pru", Number: "2b", Counter: "subfigure", Entity: int64(1),
			TargetEntity: test.target, Seq: test.seq}
		if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{test.want}) {
			t.Errorf("label at %d: blocks %v, want %s", test.seq, got, test.want)
		}
	}
}

func figureCaption(entity, seq int64) map[string]any {
	record := captionContext(entity, 1, seq)
	record["category"] = "figure"
	return record
}

// aastex's \tablecaption{… \label{…}} writes the label before the longtable records its caption row (papers5/1210): the first
// row with the label's anchor after it is the label's own, where none precedes it.
func TestLongtableLabelInsideItsCaptionNamesTheCaptionRowAfterIt(t *testing.T) {
	cell := &Span{Type: "text", Text: "Table 2: Spectral lines", HasText: true}
	grid := &Block{ID: "grid", Type: "paragraph", Entity: int64(5), Content: []*Span{cell}}
	e := testEvidence([]map[string]any{
		captionContext(4, 3, 40),
		{"kind": "rich_table", "type": "caption", "source": "native-array-cells", "anchor": "table.2",
			"cell": int64(9), "seq": int64(30)},
	}, []*Block{textBlock("next", "paragraph", int64(4), "Table 3: Source intensities"), grid})
	e.origins[cell] = &SpanOrigin{Cell: int64(9), HasCell: true}
	label := &LabelRecord{Name: "t:detections", Number: "2", Counter: "table", Anchor: "table.2", Entity: int64(5),
		TargetEntity: int64(0), Seq: int64(29)}
	if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{"grid"}) {
		t.Errorf("blocks %v, want the caption row's block", got)
	}
}

// A class that records no counter and leaves the enclosing section's anchor on the label
// (aastex63's \startlongtable\begin{deluxetable*} before the longtable sets its own anchor)
// still names the immediately following caption row in the same entity whose anchor prints
// its own table number (papers2/0372 tab:nightlog).
func TestLongtableLabelWithoutTableAnchorNamesItsCaptionRow(t *testing.T) {
	cell := &Span{Type: "text", Text: "Table 4. Journal of observations", HasText: true}
	grid := &Block{ID: "grid", Type: "paragraph", Entity: int64(5), Content: []*Span{cell}}
	cont := textBlock("cont", "paragraph", int64(5), "Table 4 (continued)")
	e := testEvidence([]map[string]any{
		{"kind": "rich_table", "type": "caption", "source": "native-array-cells", "anchor": "table.4",
			"cell": int64(9), "seq": int64(30)},
	}, []*Block{grid, cont})
	e.origins[cell] = &SpanOrigin{Cell: int64(9), HasCell: true}
	for _, anchor := range []string{"appendix.A", "section.2"} {
		label := &LabelRecord{Name: "tab:nightlog", Number: "4", Counter: "", Anchor: anchor,
			Entity: int64(5), TargetEntity: int64(0), Seq: int64(29)}
		if got := blockIDs(e.richCaptionBlocks(label)); !slices.Equal(got, []string{"grid"}) {
			t.Errorf("%s richCaptionBlocks = %v, want [grid]", anchor, got)
		}
		if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{"grid"}) {
			t.Errorf("%s targetBlocks = %v, want [grid]", anchor, got)
		}
	}
}

// Uncounted labels without an anchor (nil/empty), with non-sectioning/non-table prefixes
// (theorem.1, figure.1), or with sectioning anchors that belong to headings, match the section's
// own number, have a positive TargetEntity/Formula, follow rather than precede the caption, sit
// in another entity, or have an intervening table caption must not bind to a rich_table caption.
func TestRichCaptionBlocksRejectsNilAnchorAndNonTablePrefixes(t *testing.T) {
	cell := &Span{Type: "text", Text: "Table 4: Results", HasText: true}
	emptyAnchorCell := &Span{Type: "text", Text: "Table 1: Unanchored", HasText: true}
	grid := &Block{ID: "grid", Type: "paragraph", Entity: int64(5), Content: []*Span{cell}}
	emptyGrid := &Block{ID: "emptyGrid", Type: "paragraph", Entity: int64(6), Content: []*Span{emptyAnchorCell}}
	e := testEvidence([]map[string]any{
		{"kind": "rich_table", "type": "caption", "source": "native-array-cells", "anchor": "table.4",
			"cell": int64(9), "seq": int64(30)},
		{"kind": "rich_table", "type": "caption", "source": "native-array-cells", "anchor": nil,
			"cell": int64(10), "seq": int64(32)},
		{"kind": "rich_table", "type": "caption", "source": "native-array-cells", "anchor": "",
			"cell": int64(11), "seq": int64(34)},
		{"kind": "label", "name": "nilanchor", "number": "4", "counter": "", "anchor": nil,
			"entity": int64(5), "target_entity": int64(0), "seq": int64(29)},
	}, []*Block{grid, emptyGrid})
	e.origins[cell] = &SpanOrigin{Cell: int64(9), HasCell: true}
	e.origins[emptyAnchorCell] = &SpanOrigin{Cell: int64(10), HasCell: true}

	// Decoded nil-anchor label must not match either nil/empty caption rows or numbered fallback.
	if got := blockIDs(e.richCaptionBlocks(e.input.Labels[0])); len(got) != 0 {
		t.Errorf("nil anchor matched %v, want none", got)
	}
	cases := []struct {
		name  string
		label *LabelRecord
	}{
		{"empty anchor", &LabelRecord{Name: "lbl:empty", Number: "4", Anchor: "", Entity: int64(5), TargetEntity: int64(0), Seq: int64(29)}},
		{"theorem prefix", &LabelRecord{Name: "lbl:thm", Number: "4", Anchor: "theorem.1", Entity: int64(5), TargetEntity: int64(0), Seq: int64(29)}},
		{"figure prefix", &LabelRecord{Name: "lbl:fig", Number: "4", Anchor: "figure.1", Entity: int64(5), TargetEntity: int64(0), Seq: int64(29)}},
		{"tree heading", &LabelRecord{Name: "lbl:sec", Number: "4", Anchor: "section.2", Entity: int64(5), TargetEntity: int64(0), Seq: int64(29), HasTreeHeading: true}},
		{"matching section number", &LabelRecord{Name: "lbl:sec4", Number: "4", Anchor: "section.4", Entity: int64(5), TargetEntity: int64(0), Seq: int64(29)}},
		{"positive target entity", &LabelRecord{Name: "lbl:owned", Number: "4", Anchor: "section.2", Entity: int64(5), TargetEntity: int64(1), Seq: int64(29)}},
		{"formula label", &LabelRecord{Name: "lbl:eq", Number: "4", Anchor: "section.2", Entity: int64(5), TargetEntity: int64(0), Formula: int64(1), Seq: int64(29)}},
		{"preceding caption only", &LabelRecord{Name: "lbl:after", Number: "4", Anchor: "section.2", Entity: int64(5), TargetEntity: int64(0), Seq: int64(35)}},
		{"different entity", &LabelRecord{Name: "lbl:other", Number: "4", Anchor: "section.2", Entity: int64(99), TargetEntity: int64(0), Seq: int64(29)}},
	}
	for _, tc := range cases {
		if got := blockIDs(e.richCaptionBlocks(tc.label)); len(got) != 0 {
			t.Errorf("%s matched %v, want none", tc.name, got)
		}
	}

	// An intervening table caption in the same entity prevents binding across unrelated tables.
	otherCell := &Span{Type: "text", Text: "Table 3: Other", HasText: true}
	otherGrid := &Block{ID: "otherGrid", Type: "paragraph", Entity: int64(5), Content: []*Span{otherCell}}
	e2 := testEvidence([]map[string]any{
		{"kind": "rich_table", "type": "caption", "source": "native-array-cells", "anchor": "table.3",
			"cell": int64(8), "seq": int64(30)},
		{"kind": "rich_table", "type": "caption", "source": "native-array-cells", "anchor": "table.4",
			"cell": int64(9), "seq": int64(40)},
	}, []*Block{otherGrid, grid})
	e2.origins[otherCell] = &SpanOrigin{Cell: int64(8), HasCell: true}
	e2.origins[cell] = &SpanOrigin{Cell: int64(9), HasCell: true}
	label := &LabelRecord{Name: "lbl:skip", Number: "4", Anchor: "section.2", Entity: int64(5), TargetEntity: int64(0), Seq: int64(29)}
	if got := blockIDs(e2.richCaptionBlocks(label)); len(got) != 0 {
		t.Errorf("intervening table matched %v, want none", got)
	}
}

// When an uncounted label sits in a positive table context (e.g. a table float) before a
// following rich_table caption row, it prefers the following caption row rather than an earlier
// table with the same number after a counter reset.
func TestRichCaptionBlocksPrefersFollowingRowInTableContext(t *testing.T) {
	earlierCell := &Span{Type: "text", Text: "Table 4: Earlier", HasText: true}
	laterCell := &Span{Type: "text", Text: "Table 4: Appendix", HasText: true}
	earlierGrid := &Block{ID: "earlier", Type: "paragraph", Entity: int64(2), Content: []*Span{earlierCell}}
	laterGrid := &Block{ID: "later", Type: "paragraph", Entity: int64(5), Content: []*Span{laterCell}}
	e := testEvidence([]map[string]any{
		{"kind": "float", "type": "context", "entity": int64(5), "category": "table", "seq": int64(28)},
		{"kind": "rich_table", "type": "caption", "source": "native-array-cells", "anchor": "table.4",
			"cell": int64(8), "seq": int64(10)},
		{"kind": "rich_table", "type": "caption", "source": "native-array-cells", "anchor": "table.4",
			"cell": int64(9), "seq": int64(30)},
	}, []*Block{earlierGrid, laterGrid})
	e.origins[earlierCell] = &SpanOrigin{Cell: int64(8), HasCell: true}
	e.origins[laterCell] = &SpanOrigin{Cell: int64(9), HasCell: true}
	label := &LabelRecord{Name: "tab:app", Number: "4", Counter: "", Anchor: "appendix.A",
		Entity: int64(5), TargetEntity: int64(0), Seq: int64(29)}
	if got := blockIDs(e.richCaptionBlocks(label)); !slices.Equal(got, []string{"later"}) {
		t.Errorf("blocks %v, want [later]", got)
	}
}
