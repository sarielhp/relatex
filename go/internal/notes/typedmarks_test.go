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
