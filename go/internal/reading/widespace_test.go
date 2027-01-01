// suite: unit
package reading

import "testing"

func TestAWideGapIsAsWideOnThePage(t *testing.T) {
	const quad = 10 << 16
	for _, test := range []struct {
		width int64
		want  string
	}{{quad, " \u2002"}, {quad * 4 / 3, " \u2003"}, {quad * 7 / 3, " \u2003\u2003"}, {quad * 40, " " + "\u2003\u2003\u2003\u2003\u2003\u2003\u2003\u2003\u2003\u2003"}} {
		if got := (wideGap{test.width, quad}).spaces(); got != test.want {
			t.Errorf("%d: %q, want %q", test.width, got, test.want)
		}
	}
	for role, want := range map[string]string{"paragraph": " \u2003", "section": " ", "code": " "} {
		kerns := &textKerns{wide: map[KernSlot]wideGap{{Owner: 7, Slot: 2}: {quad * 4 / 3, quad}}}
		candidate := &FlowCandidate{Owner: int64(7), Role: role, Items: []*FlowItem{{Type: "text", Text: "a"}, {Type: "text", Text: "b", Space: " "}}}
		kerns.widenAll([]*FlowCandidate{candidate})
		if got := candidate.Items[1].Space; got != want {
			t.Errorf("%s: %q, want %q", role, got, want)
		}
	}
}

// The blank before a link of ocgx2 is a hundredth of a point large: the gap is measured in the font of the link.
func TestAGapIsMeasuredInAFontOfText(t *testing.T) {
	const quad = 10 << 16
	for width, want := range map[int64]string{quad / 3: " ", quad * 4 / 3: " \u2003"} {
		kerns := &textKerns{wide: map[KernSlot]wideGap{{Owner: 7, Slot: 2}: {width, 6}}, quads: map[int64]int64{4: quad}}
		blank, link := &FlowItem{Type: "text", Space: " "}, &FlowItem{Type: "text", Text: "Lemma", Style: int64(4)}
		kerns.widenAll([]*FlowCandidate{{Owner: int64(7), Group: "paragraph", Role: "body", Items: []*FlowItem{{Type: "text", Text: "Using"}, blank, link}}})
		if blank.Space != want {
			t.Errorf("%d: %q, want %q", width, blank.Space, want)
		}
	}
}

func TestTheGapBeforeALabelIsTheLayoutOfItsList(t *testing.T) {
	gap := wideGap{2 << 20, 1 << 20}
	kerns := &textKerns{wide: map[KernSlot]wideGap{{Owner: 7, Slot: 2}: gap, {Owner: 7, Slot: 3}: gap, {Owner: 7, Slot: 4}: gap}}
	label := &FlowCandidate{Owner: int64(5), Group: "hbox", ItemLabel: true, Items: []*FlowItem{{Type: "text", Text: "1"}}}
	flow := &FlowCandidate{Owner: int64(7), Group: "paragraph", Role: "theorem", Items: []*FlowItem{{Type: "text", Text: "T"},
		{Type: "text", Text: "1", Space: " "}, {Type: "text", Text: "L", Space: " "}, {Type: "text", Text: "x", Space: " "}}}
	kerns.widenAll([]*FlowCandidate{label, flow})
	if flow.Items[1].Space != " " || flow.Items[2].Space != " " || flow.Items[3].Space == " " {
		t.Errorf("spaces %q %q %q", flow.Items[1].Space, flow.Items[2].Space, flow.Items[3].Space)
	}
}

// The label of IEEEtran's lists is a formula; the gap behind another formula is the author's.
func TestTheGapBehindALabelThatIsAFormula(t *testing.T) {
	for formula, want := range map[int64]string{4: " ", 5: " \u2003"} {
		kerns := &textKerns{wide: map[KernSlot]wideGap{{Owner: 7, Slot: 2}: {4 << 20, 3 << 20}}}
		label := &FlowCandidate{Owner: int64(5), Group: "math", ItemLabel: true, Items: []*FlowItem{{Type: "math", Formula: int64(4)}}}
		flow := &FlowCandidate{Owner: int64(7), Group: "paragraph", Role: "list_item",
			Items: []*FlowItem{{Type: "math", Formula: formula}, {Type: "text", Text: "We", Space: " "}}}
		kerns.widenAll([]*FlowCandidate{label, flow})
		if got := flow.Items[1].Space; got != want {
			t.Errorf("formula %d: %q, want %q", formula, got, want)
		}
	}
}

// "I\hspace{1em}Big" of a part in the contents has one space behind its number, as "1 Start" and as \numberline gives it in a tagged document; a gap in
// the title stays, and so does one behind a number outside the contents.
func TestTheGapBehindTheNumberOfAContentsEntry(t *testing.T) {
	read := func(inContents bool, texts ...string) string {
		kerns := &textKerns{wide: map[KernSlot]wideGap{}, entries: map[int64]bool{}}
		if inContents {
			kerns.observeContents(newRecordView(map[string]any{"type": "begin"}))
			kerns.observeContents(newRecordView(map[string]any{"type": "entry"}))
		}
		flow := &FlowCandidate{Owner: int64(7), Group: "paragraph", Role: "paragraph"}
		for at, text := range texts {
			space := " "
			if at == 0 {
				space = ""
			} else {
				kerns.observeWide(newRecordView(map[string]any{"owner": int64(7), "slot": int64(at + 1), "width": int64(1 << 20), "quad": int64(1 << 20)}))
			}
			flow.Items = append(flow.Items, &FlowItem{Type: "text", Text: text, Space: space})
		}
		kerns.widenAll([]*FlowCandidate{flow})
		return itemsText(flow.Items)
	}
	for want, got := range map[string]string{
		"I Big":           read(true, "I", "Big"),
		"A.1 Big \u2002x": read(true, "A.1", "Big", "x"),
		"Big \u2002one":   read(true, "Big", "one"),
		"I \u2002Big":     read(false, "I", "Big"),
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
