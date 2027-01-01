package notes

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

func typedFixture(star string, extra []*Span) (*Notes, []*Block, *view) {
	var styles StyleRecords
	roman, symbol := styles.Intern("roman"), styles.Intern("symbol")
	content := append([]*Span{
		{Type: "text", Text: "Kenton White", Style: roman, HasStyle: true},
		{Type: "text", Text: star, Style: symbol, HasStyle: true},
		{Type: "text", Text: "Algonquin", Style: roman, HasStyle: true},
	}, extra...)
	block := &Block{ID: "b1", Entity: 0, Owner: 5, HasOwner: true, Content: content}
	n := &Notes{
		contexts:   map[int64]ContextRec{0: {Role: "document", Parent: 0}},
		marks:      omap.New[int64, MarkRec](),
		bodies:     omap.New[int64, BodyRec](),
		owners:     map[int64]OwnerRec{5: {Owner: 5, Seq: 10}},
		membership: &Membership{},
	}
	n.bodies.Set(1, BodyRec{Note: 1, Seq: 20})
	v := &view{
		id: 1, number: "*", hasNumber: true,
		blocks: []*Block{{ID: "b2"}},
		labels: []Label{{Text: "*"}},
	}
	n.views = omap.New[int64, *view]()
	n.views.Set(1, v)
	return n, []*Block{block}, v
}

func TestTypedMarkLinked(t *testing.T) {
	n, blocks, v := typedFixture("*", nil)
	if err := n.linkTypedMarks(blocks); err != nil {
		t.Fatal(err)
	}
	span := blocks[0].Content[1]
	if span.Type != "note_reference" || !span.HasNote || span.Note != 1 || !span.HasMark || span.Mark != 1 || len(v.callsites) != 1 {
		t.Fatalf("typed call not linked: %+v %+v", span, v.callsites)
	}
	if !span.LinkedTyped {
		t.Errorf("LinkedTyped not set on %+v", span)
	}
}

// "Use \\texttt{*} to match every name": a sign of the text, whatever note has the same mark.
func TestASignBetweenBlanksIsNoCall(t *testing.T) {
	n, blocks, v := typedFixture("*", nil)
	content := blocks[0].Content
	content[0].Text, content[2].Text = "Use ", " to match"
	if err := n.linkTypedMarks(blocks); err != nil {
		t.Fatal(err)
	}
	if content[1].Type != "text" || len(v.callsites) != 0 {
		t.Errorf("the sign was read as a call: %+v", content[1])
	}
	content[0].Text = "Use"
	if err := n.linkTypedMarks(blocks); err != nil {
		t.Fatal(err)
	}
	if content[1].Type != "note_reference" {
		t.Errorf("the mark right behind a word was not read as a call: %+v", content[1])
	}
}

func TestTypedMarkAmbiguousOrWrong(t *testing.T) {
	n, blocks, v := typedFixture("1", nil)
	if n.uncalledSymbol(v) == "" || len(n.typedCalls(blocks)["1"]) != 0 {
		t.Errorf("a digit is never a typed call, a symbol note is wanted")
	}
}

func TestFootnotemarkFindsBareFootnotetext(t *testing.T) {
	n, _, v := typedFixture("*", nil)
	v.labels = []Label{{Text: "†"}}
	call := &Span{Type: "note_reference", Text: "†"}
	if note, ok, key := n.typedTarget(call); !ok || note != 1 || key != "†" {
		t.Errorf("the footnotemark printing † belongs to the note printing †: %v %v %q", note, ok, key)
	}
	if _, ok, _ := n.typedTarget(&Span{Text: "‡"}); ok {
		t.Errorf("a different symbol must not link")
	}
	if note, ok, _ := n.typedTarget(call); !ok || note != 1 {
		t.Errorf("a mark after the note body (footnotetext before maketitle) links: %v %v", note, ok)
	}
}

func TestFootnotemarkAmbiguousNotes(t *testing.T) {
	n, _, v := typedFixture("*", nil)
	v.labels = []Label{{Text: "†"}}
	n.bodies.Set(2, BodyRec{Note: 2, Seq: 21})
	n.views.Set(2, &view{id: 2, blocks: []*Block{{ID: "b3"}}, labels: []Label{{Text: "†"}}})
	if _, ok, _ := n.typedTarget(&Span{Text: "†"}); ok {
		t.Errorf("two notes printing the same mark are ambiguous")
	}
}

func TestTypedMarkBeforeBodyOnly(t *testing.T) {
	n, blocks, v := typedFixture("*", nil)
	n.owners[5] = OwnerRec{Owner: 5, Seq: 30}
	if err := n.linkTypedMarks(blocks); err != nil {
		t.Fatal(err)
	}
	if len(v.callsites) != 0 {
		t.Errorf("a mark after the note body must not link")
	}
}

func TestTypedMarkCallsOneNoteTwice(t *testing.T) {
	var styles StyleRecords
	again := []*Span{
		{Type: "text", Text: "x", Style: styles.Intern("roman"), HasStyle: true},
		{Type: "text", Text: "*", Style: styles.Intern("symbol"), HasStyle: true},
	}
	n, blocks, v := typedFixture("*", again)
	if err := n.linkTypedMarks(blocks); err != nil {
		t.Fatal(err)
	}
	if len(v.callsites) != 2 {
		t.Errorf("an equal-contribution mark on two authors calls its one note twice: %v", v.callsites)
	}
}

func TestTypedMarkTwoUncalledNotesAmbiguous(t *testing.T) {
	n, blocks, v := typedFixture("*", nil)
	n.bodies.Set(2, BodyRec{Note: 2, Seq: 21})
	n.views.Set(2, &view{id: 2, number: "*", hasNumber: true, blocks: []*Block{{ID: "b3"}}, labels: []Label{{Text: "*"}}})
	if err := n.linkTypedMarks(blocks); err != nil {
		t.Fatal(err)
	}
	if len(v.callsites) != 0 {
		t.Errorf("two notes printing the same symbol must not link: %v", v.callsites)
	}
}

// A bold sign of the text's own size is no call where a smaller, raised one is; that one may stand in the paragraph the note was made in.
func TestTypedMarkSmallerThanItsText(t *testing.T) {
	var styles StyleRecords
	sized := func(size int64) StyleRef { return styles.Intern(map[string]any{"size_sp": size}) }
	text, small := sized(655360), sized(458752)
	n, blocks, v := typedFixture("*", nil)
	bold := styles.Intern(map[string]any{"size_sp": int64(655360), "series": "b"})
	for index, style := range []StyleRef{text, bold, text} {
		blocks[0].Content[index].Style = style
	}
	raised := &Block{ID: "b3", Owner: 6, HasOwner: true, Content: []*Span{
		{Type: "text", Text: "Estimated values", Style: text, HasStyle: true}, {Type: "text", Text: "*", Style: small, HasStyle: true},
	}}
	n.owners[6] = OwnerRec{Owner: 6, Seq: 22}
	if err := n.linkTypedMarks(append(blocks, raised)); err != nil {
		t.Fatal(err)
	}
	if blocks[0].Content[1].Type != "text" || raised.Content[1].Type != "note_reference" || len(v.callsites) != 1 {
		t.Errorf("bold %q, raised %q, %d calls", blocks[0].Content[1].Type, raised.Content[1].Type, len(v.callsites))
	}
	n, _, v = typedFixture("*", nil)
	raised.Content[1].Type = "text"
	n.owners[6], n.owners[7] = OwnerRec{Owner: 6, Seq: 24}, OwnerRec{Owner: 7, Seq: 22}
	if err := n.linkTypedMarks([]*Block{raised}); err != nil {
		t.Fatal(err)
	}
	if len(v.callsites) != 0 {
		t.Error("a mark behind another paragraph calls the note before it")
	}
}
