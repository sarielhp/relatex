package reading

import (
	"testing"
)

// A list item opens with its label: the body fill a metropolis block=fill block ships after its
// title stays with the title's paragraph instead of opening the item (case
// 20261124-block-fill-rule-item); a paragraph after the same fill still takes it.
func TestAListItemDoesNotAdoptTheFillBeforeIt(t *testing.T) {
	for _, role := range []string{"list_item", "paragraph"} {
		e := testEvidence(nil, nil)
		title := e.proseBlock(&FlowCandidate{Owner: int64(1), Role: "paragraph", Group: "paragraph", Entity: int64(7)}, int64(1))
		title.Content = []*Span{{Type: "text", Text: "B", HasText: true}, overlayRule()}
		body := e.proseBlock(&FlowCandidate{Owner: int64(2), Role: role, Group: "paragraph", Entity: int64(8)}, int64(1))
		titleSpans, bodySpans := len(title.Content), len(body.Content)
		if role == "list_item" && (titleSpans != 2 || bodySpans != 0) {
			t.Errorf("the item took the fill: title %d spans, item %d", titleSpans, bodySpans)
		}
		if role == "paragraph" && (titleSpans != 1 || bodySpans != 1) {
			t.Errorf("the paragraph did not take the fill: title %d spans, paragraph %d", titleSpans, bodySpans)
		}
	}
}

// The body's first item never joins the run-in title's last span, and the title's slots name the
// title in the slot blocks.
func TestRuninTitleKeepsItsSpans(t *testing.T) {
	block := &Block{ID: "b1", Content: []*Span{{Type: "text", Text: "Setup.", HasText: true}}, TitleSpans: 1, HasTitleSpans: true}
	if !titleEdge(block, &FlowItem{Text: " We", HasText: true}) || titleEdge(block, &FlowItem{Text: "!", HasText: true, RunInTitle: true}) {
		t.Error("only a body item stops at the title's end")
	}
	push(block, &Span{Type: "text", Text: " We", HasText: true})
	if titleEdge(block, &FlowItem{Text: " start", HasText: true}) {
		t.Error("the body goes on after its first span")
	}
	e := &Evidence{activeSlot: 2, slotBlocks: map[SlotKey]*Block{}}
	owner := &FlowCandidate{Owner: int64(5)}
	e.titleSlot(owner, int64(1))
	e.slotBlocks[SlotKey{5, 2, 1}], e.slotBlocks[SlotKey{5, 3, 1}] = block, block
	slots := e.SlotBlocks()
	if slots[SlotKey{5, 2, 1}] != "b1"+TitleSuffix || slots[SlotKey{5, 3, 1}] != "b1" {
		t.Errorf("slot blocks %v", slots)
	}
}

// A run-in title's math names the heading context that set it (M.runin_begin holds the heading's
// context around the title), even when the visible title ships in another context's paragraph.
func TestRuninTitleMathNamesItsHeading(t *testing.T) {
	e := testEvidence([]map[string]any{
		{"kind": "heading", "type": "context", "entity": int64(7), "counter": "paragraph", "runin": true},
		{"kind": "heading", "type": "context", "entity": int64(8), "counter": "subsection", "runin": false},
		{"kind": "math_candidate", "entity": int64(7), "formula": int64(44), "display": false},
		{"kind": "math", "entity": int64(7), "formula": int64(44)},
		{"kind": "math_candidate", "entity": int64(8), "formula": int64(45), "display": false},
		{"kind": "math", "entity": int64(8), "formula": int64(45)},
	}, nil)
	if heading, ok := e.titleHeading(&FlowItem{Type: "math", Formula: int64(44), RunInTitle: true}); !ok || heading != int64(7) {
		t.Errorf("title math names %v (%v), want the run-in heading 7", heading, ok)
	}
	if _, ok := e.titleHeading(&FlowItem{Type: "math", Formula: int64(44)}); ok {
		t.Error("math outside a run-in title names no heading")
	}
	if _, ok := e.titleHeading(&FlowItem{Type: "math", Formula: int64(45), RunInTitle: true}); ok {
		t.Error("a displayed heading's math names no run-in title")
	}
}

// A mixed text+math run-in title (e.g. \paragraph{Case $x=1$.}) propagates TitleEntity across
// observeTitled whether the math item is observed directly or sits earlier in the title span.
func TestRuninObserveTitledMixedTextAndMath(t *testing.T) {
	records := []map[string]any{
		{"kind": "heading", "type": "context", "entity": int64(7), "counter": "paragraph", "runin": true},
		{"kind": "math_candidate", "seq": int64(5), "formula": int64(44), "display": false},
		{"kind": "math_fragment", "fragment": int64(10), "nodes": int64(1)},
		{"kind": "math", "entity": int64(7), "formula": int64(44)},
	}
	e := testEvidence(records, nil)
	e.retention = &MathRetention{
		Status:      "verified",
		Occurrences: []RetentionOccurrence{{ID: int64(1), Formula: int64(44), Fragments: []any{int64(10)}}},
	}
	e.mathNodes = []nodeKey{{int64(44), int64(10), int64(1)}}
	owner := &FlowCandidate{Owner: int64(1), Group: "paragraph", Role: "paragraph", Entity: int64(20), Seq: int64(10)}
	e.owners.Set(owner.Owner, owner)

	items := []*FlowItem{
		{Type: "text", Text: "Case", HasText: true, Space: "", HasSpace: true, RunInTitle: true},
		{Type: "math", Formula: int64(44), Fragment: int64(10), Position: int64(1), Space: " ", HasSpace: true, RunInTitle: true},
		{Type: "text", Text: ".", HasText: true, Space: "", HasSpace: true, RunInTitle: true},
		{Type: "text", Text: " Body.", HasText: true, Space: " ", HasSpace: true},
	}
	for _, item := range items {
		requireReadingSuccess(t, e.observeTitled(item, owner, int64(1)))
	}
	if len(e.blocks) != 1 {
		t.Fatalf("blocks %d, want 1", len(e.blocks))
	}
	block := e.blocks[0]
	if !block.HasTitleSpans || block.TitleSpans != 4 {
		t.Errorf("title spans = %d (%v), want 4", block.TitleSpans, block.HasTitleSpans)
	}
	if !block.HasTitleEntity || block.TitleEntity != int64(7) {
		t.Errorf("title entity = %v (%v), want 7", block.TitleEntity, block.HasTitleEntity)
	}

	// Even when a trailing text item extends a title span that already contains a math span without
	// TitleEntity yet, observeTitled inspects all spans in the title and propagates TitleEntity.
	e2 := testEvidence(records, nil)
	owner2 := &FlowCandidate{Owner: int64(2), Group: "paragraph", Role: "paragraph", Entity: int64(20), Seq: int64(10)}
	e2.owners.Set(owner2.Owner, owner2)
	pre := &Block{
		ID: "b1", Type: "paragraph", Owner: int64(2), Entity: int64(20),
		Content: []*Span{
			{Type: "text", Text: "Case ", HasText: true},
			{Type: "math", Formula: int64(44)},
		},
		TitleSpans: 2, HasTitleSpans: true,
	}
	e2.blocks = []*Block{pre}
	e2.lastBlocks[partition{}] = pre
	e2.lastKeys[partition{}] = blockKey{owner: int64(2), uses: 0}
	requireReadingSuccess(t, e2.observeTitled(&FlowItem{Type: "text", Text: ".", HasText: true, Space: "", HasSpace: true, RunInTitle: true}, owner2, int64(1)))
	if !pre.HasTitleEntity || pre.TitleEntity != int64(7) {
		t.Errorf("trailing title item title entity = %v (%v), want 7", pre.TitleEntity, pre.HasTitleEntity)
	}
	if !pre.HasTitleSpans || pre.TitleSpans != 3 {
		t.Errorf("trailing title item title spans = %d (%v), want 3", pre.TitleSpans, pre.HasTitleSpans)
	}
}

// Consecutive run-in headings with no body between them (papers3/0853: \subsection{The
// crystal $\mathcal B_X$} then \subsubsection{Definition of crystal}): the first title's
// math ships stamped with the second heading's context, but the title's block is the first
// heading's own paragraph, so it keeps its entity and gains no TitleEntity.
func TestRuninConsecutiveHeadingMathDoesNotRenameItsBlock(t *testing.T) {
	records := []map[string]any{
		{"kind": "heading", "type": "context", "entity": int64(7), "counter": "subsection", "runin": true},
		{"kind": "heading", "type": "context", "entity": int64(8), "counter": "subsubsection", "runin": true},
		{"kind": "math_candidate", "seq": int64(5), "formula": int64(44), "display": false},
		{"kind": "math_fragment", "fragment": int64(10), "nodes": int64(1)},
		{"kind": "math", "entity": int64(8), "formula": int64(44)},
	}
	e := testEvidence(records, nil)
	e.retention = &MathRetention{
		Status:      "verified",
		Occurrences: []RetentionOccurrence{{ID: int64(1), Formula: int64(44), Fragments: []any{int64(10)}}},
	}
	e.mathNodes = []nodeKey{{int64(44), int64(10), int64(1)}}
	owner := &FlowCandidate{Owner: int64(1), Group: "paragraph", Role: "paragraph", Entity: int64(7), Seq: int64(10)}
	e.owners.Set(owner.Owner, owner)
	items := []*FlowItem{
		{Type: "text", Text: "7.1.", HasText: true, Space: "", HasSpace: true, RunInTitle: true},
		{Type: "math", Formula: int64(44), Fragment: int64(10), Position: int64(1), Space: " ", HasSpace: true, RunInTitle: true},
		{Type: "text", Text: ".", HasText: true, Space: "", HasSpace: true, RunInTitle: true},
	}
	for _, item := range items {
		requireReadingSuccess(t, e.observeTitled(item, owner, int64(1)))
	}
	if len(e.blocks) != 1 {
		t.Fatalf("blocks %d, want 1", len(e.blocks))
	}
	block := e.blocks[0]
	if block.Entity != int64(7) {
		t.Errorf("block entity = %v, want the subsection 7", block.Entity)
	}
	if block.HasTitleEntity {
		t.Errorf("title entity = %v, want none (the block's own heading 7 stands)", block.TitleEntity)
	}
	if !block.HasTitleSpans || block.TitleSpans != 4 {
		t.Errorf("title spans = %d (%v), want 4 (the math item reads as two spans)", block.TitleSpans, block.HasTitleSpans)
	}
}

// titleHeading ignores nil entities in heading and math records and handles nil items safely.
func TestRuninTitleHeadingSkipsNilEntities(t *testing.T) {
	e := testEvidence([]map[string]any{
		{"kind": "heading", "type": "context", "entity": nil, "counter": "paragraph", "runin": true},
		{"kind": "math", "entity": nil, "formula": int64(44)},
	}, nil)
	if heading, ok := e.titleHeading(&FlowItem{Type: "math", Formula: int64(44), RunInTitle: true}); ok || heading != nil {
		t.Errorf("nil entity heading returned %v (%v), want none", heading, ok)
	}
	if heading, ok := e.titleHeading(nil); ok || heading != nil {
		t.Errorf("nil item returned %v (%v), want none", heading, ok)
	}
}

func overlayRule() *Span {
	const width int64 = 500
	return &Span{
		Type: "rule", WidthSP: width, HeightSP: int64(10), DepthSP: int64(0),
		MarginLeftSP: int64(0), MarginRightSP: -width, HasMargins: true,
	}
}

// A frame title's fill rules, shipped under the title text, go with the title's heading.
func TestOverlayRulesBeforeAHeadingMoveWithIt(t *testing.T) {
	text := &Span{Type: "text", Text: "Frames", HasText: true}
	previous := &Block{ID: "b1", Type: "paragraph", Content: []*Span{text, overlayRule()}}
	heading := &Block{ID: "b2", Type: "section", Content: []*Span{{Type: "text", Text: "Title", HasText: true}}}
	adoptOverlayRules(previous, heading)
	if len(previous.Content) != 1 {
		t.Errorf("paragraph keeps %v, want its text only", previous.Content)
	}
	if len(heading.Content) != 2 || heading.Content[0].Type != "rule" || heading.Content[1].Text != "Title" {
		t.Errorf("heading content %v, want the rule then the title", heading.Content)
	}
}

// A black rule kerned back over that is taller than wide is a drawing's edge (chessboard's frame at
// the end of a beamer column, decision 144): it stays, so the list item after it opens with its
// drawn marker. A coloured fill of the same shape is a background and moves.
func TestOverlayStrokeStaysAndColouredFillMoves(t *testing.T) {
	text := &Span{Type: "text", Text: "1 2 3 4 5", HasText: true}
	stroke := &Span{
		Type: "rule", WidthSP: int64(52420), HeightSP: int64(6606020), DepthSP: int64(52420),
		MarginLeftSP: int64(0), MarginRightSP: int64(-52420), HasMargins: true,
	}
	previous := &Block{Content: []*Span{text, stroke}}
	item := &Block{Content: []*Span{}}
	adoptOverlayRules(previous, item)
	if len(previous.Content) != 2 || len(item.Content) != 0 {
		t.Error("a drawing's edge must stay with its paragraph")
	}
	if !itemMarkerTaken(item, &FlowItem{ItemMarker: "square", HasItemMarker: true}, []any{int64(318946), int64(318946), int64(0)}) {
		t.Error("the item after a drawing's edge must take its drawn marker")
	}
	fill := &Span{
		Type: "rule", WidthSP: int64(52420), HeightSP: int64(6606020), DepthSP: int64(0),
		MarginLeftSP: int64(0), MarginRightSP: int64(-52420), HasMargins: true, Color: "#e6e6e6",
	}
	previous = &Block{Content: []*Span{text, fill}}
	block := &Block{Content: []*Span{}}
	adoptOverlayRules(previous, block)
	if len(previous.Content) != 1 || len(block.Content) != 1 {
		t.Error("a coloured fill must move to the block it sits under")
	}
}

// A fill rule followed by text in its own paragraph, or a rule that is no overlay, stays.
func TestOverlayRulesFollowedByTextOrPlainStay(t *testing.T) {
	text := &Span{Type: "text", Text: "after", HasText: true}
	previous := &Block{ID: "b1", Content: []*Span{overlayRule(), text}}
	adoptOverlayRules(previous, &Block{})
	if len(previous.Content) != 2 {
		t.Error("a fill rule followed by text must stay")
	}
	plain := &Span{Type: "rule", WidthSP: int64(500), MarginLeftSP: int64(0), MarginRightSP: int64(0), HasMargins: true}
	previous = &Block{Content: []*Span{text, plain}}
	heading := &Block{}
	adoptOverlayRules(previous, heading)
	if len(previous.Content) != 2 || len(heading.Content) != 0 {
		t.Error("a rule that overlays nothing must stay")
	}
	only := &Block{Content: []*Span{overlayRule()}}
	adoptOverlayRules(only, heading)
	if len(only.Content) != 1 {
		t.Error("a paragraph must not be emptied")
	}
}

// TestRuninTitleBeforeAMarkIsNoNoteCall: a \footnote right after \paragraph{Chinese:} starts the
// paragraph, whose run-in title glyphs carry the mark (papers6:1491); they read as the title, the
// mark's own glyph stays the call. A mark printed only inside the title (\paragraph{T\footnote{..}},
// slides:0013) is the title's call and keeps its mark.
func TestRuninTitleBeforeAMarkIsNoNoteCall(t *testing.T) {
	title := &FlowItem{Type: "text", Text: "C", HasText: true, RunInTitle: true, NoteMark: int64(4)}
	call := &FlowItem{Type: "text", Text: "4", HasText: true, NoteMark: int64(4)}
	inside := &FlowItem{Type: "text", Text: "2", HasText: true, RunInTitle: true, NoteMark: int64(2)}
	e := &Evidence{input: &StreamInput{FlowCandidates: []*FlowCandidate{
		{Items: []*FlowItem{call}},
		{Items: []*FlowItem{title}},
		{Items: []*FlowItem{inside}},
	}}}
	e.dropRunInMark(title)
	e.dropRunInMark(call)
	e.dropRunInMark(inside)
	if title.NoteMark != nil || !title.RunInTitle {
		t.Errorf("title %+v", title)
	}
	if call.NoteMark != int64(4) || inside.NoteMark != int64(2) {
		t.Errorf("call %+v, mark inside the title %+v", call, inside)
	}
	_ = map[string]any{}
}

// TestRuninTitleBeforeAReferenceIsNoReference: a \hyperref/\ref right after \paragraph{Slow algorithm.}
// starts the paragraph, whose run-in title glyphs carry the reference too (books/0003); they read as
// the title, while the reference's own glyphs keep the reference. A reference printed only inside the
// title (\paragraph{Proof of \ref{...}}) stays on the title.
func TestRuninTitleBeforeAReferenceIsNoReference(t *testing.T) {
	title := &FlowItem{Type: "text", Text: "S", HasText: true, RunInTitle: true, Reference: int64(15)}
	body := &FlowItem{Type: "text", Text: "L", HasText: true, Reference: int64(15)}
	mathTitle := &FlowItem{Type: "math", RunInTitle: true, Reference: int64(16)}
	mathBody := &FlowItem{Type: "math", Reference: int64(16)}
	inside := &FlowItem{Type: "text", Text: "1", HasText: true, RunInTitle: true, Reference: int64(22)}
	sameIDMark := &FlowItem{Type: "text", Text: "2", HasText: true, NoteMark: int64(22)}
	e := &Evidence{input: &StreamInput{FlowCandidates: []*FlowCandidate{
		{Items: []*FlowItem{title, body, mathTitle, mathBody}},
		{Items: []*FlowItem{inside, sameIDMark}},
	}}}
	e.dropRunInReference(title)
	e.dropRunInReference(body)
	e.dropRunInReference(mathTitle)
	e.dropRunInReference(mathBody)
	e.dropRunInReference(inside)
	if title.Reference != nil || mathTitle.Reference != nil || !title.RunInTitle {
		t.Errorf("title %+v, mathTitle %+v, want nil Reference", title, mathTitle)
	}
	if body.Reference != int64(15) || mathBody.Reference != int64(16) || inside.Reference != int64(22) {
		t.Errorf("body %+v, mathBody %+v, reference inside title %+v", body, mathBody, inside)
	}
}

// A block of fill rules alone, read just before a heading (the first frame's title box), joins the
// heading and leaves the reading; its number stays unused. Before a paragraph it stays.
func TestFillBlockBeforeAHeadingJoinsIt(t *testing.T) {
	fill := overlayRule()
	fill.Color = "#3333b3"
	previous := &Block{ID: "b1", Type: "paragraph", Content: []*Span{fill}}
	heading := &Block{ID: "b2", Type: "section", Content: []*Span{{Type: "text", Text: "T", HasText: true}}}
	e := &Evidence{blocks: []*Block{previous, heading}}
	e.retireFillBlock(previous, heading)
	if len(e.blocks) != 1 || e.blocks[0].ID != "b2" || e.multline.retired != 1 {
		t.Fatalf("blocks %v retired %d, want the heading alone", e.blocks, e.multline.retired)
	}
	if len(heading.Content) != 2 || heading.Content[0].Type != "rule" {
		t.Errorf("heading content %v, want the fill then the title", heading.Content)
	}
	paragraph := &Block{ID: "b2", Type: "paragraph", Content: []*Span{{Type: "text", Text: "A", HasText: true}}}
	previous = &Block{ID: "b1", Type: "paragraph", Content: []*Span{fill}}
	e = &Evidence{blocks: []*Block{previous, paragraph}}
	e.retireFillBlock(previous, paragraph)
	if len(e.blocks) != 2 {
		t.Error("a fill block before a paragraph must stay")
	}
}
