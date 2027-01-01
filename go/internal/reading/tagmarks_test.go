package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/textstyle"
)

func markedParagraph(t *testing.T, e *Evidence, items ...*FlowItem) *Block {
	t.Helper()
	block := &Block{Type: "paragraph", Entity: int64(7)}
	for _, item := range items {
		requireReadingSuccess(t, e.appendText(block, item, spanPaint{}, nil))
	}
	return block
}

// A paragraph of tag material is the equation's number by the collector's mark, whatever its shape
// (\tag{by computation}); one that mixes tag material and other text is not; an unmarked paragraph is
// judged by its shape, as before the mark.
func TestMarkedTagIsAnEquationNumber(t *testing.T) {
	e := &Evidence{textStyles: testCatalog(textstyle.Catalog{})}
	long := markedParagraph(t, e, &FlowItem{Text: "(by computation)", HasText: true, Space: "", HasSpace: true, Tag: true})
	if isEquationNumber(long) || !e.isMarkedEquationNumber(long) {
		t.Error("a marked long tag is not read as the number")
	}
	mixed := markedParagraph(t, e,
		&FlowItem{Text: "(1)", HasText: true, Space: "", HasSpace: true, Tag: true},
		&FlowItem{Text: "and", HasText: true, Space: " ", HasSpace: true})
	if e.isMarkedEquationNumber(mixed) {
		t.Error("tag material mixed with text is read as a number")
	}
	shaped := markedParagraph(t, e, &FlowItem{Text: "(2)", HasText: true, Space: "", HasSpace: true})
	if !e.isMarkedEquationNumber(shaped) {
		t.Error("an unmarked (2) lost the shape fallback")
	}
}

// A display whose marked tag holds no math (\tag*{x}, attached before the formula) prints "x" by the
// mark; the same spans unmarked do not (a text-only tag is taggedDisplays').
func TestMarkedTextTagPrintsOnItsDisplay(t *testing.T) {
	formulas := omap.New[any, *FormulaCandidate]()
	formulas.Set(int64(3), &FormulaCandidate{Formula: int64(3), Display: true})
	for _, marked := range []bool{true, false} {
		e := &Evidence{textStyles: testCatalog(textstyle.Catalog{}), formulas: formulas}
		tag := markedParagraph(t, e, &FlowItem{Text: "(B)", HasText: true, Space: "", HasSpace: true, Tag: marked})
		display := &Block{Type: "display_math", Entity: int64(7),
			Content: append(append([]*Span{}, tag.Content...), &Span{Type: "math", Formula: int64(3)})}
		if got := e.printsMathDisplayTag(display, "B"); got != marked {
			t.Errorf("marked=%v: display prints (B) = %v", marked, got)
		}
	}
}

func qedSpan(name string) *Span {
	return &Span{Type: "symbol", Name: name}
}

func TestAttachQEDTagNumbers(t *testing.T) {
	t.Run("trailing tag then qed splits tag onto display", func(t *testing.T) {
		owners := omap.New[any, *FlowCandidate]()
		owners.Set(int64(75), &FlowCandidate{Owner: int64(75), Items: []*FlowItem{
			{Type: "text", Text: "(", Tag: true}, {Type: "text", Text: "2", Tag: true},
			{Type: "text", Text: ")", Tag: true}, {Type: "symbol"},
		}})
		e := &Evidence{textStyles: testCatalog(textstyle.Catalog{}), owners: owners, slotBlocks: map[SlotKey]*Block{}}
		display := &Block{ID: "d", Type: "display_math", Entity: int64(5), Pages: []any{int64(1)},
			Content: []*Span{{Type: "math", Formula: int64(1)}}}
		para := markedParagraph(t, e, &FlowItem{Text: "(2)", HasText: true, Space: "", HasSpace: true, Tag: true})
		para.ID, para.Entity, para.Pages = "q", int64(5), []any{int64(1)}
		para.Content = append(para.Content, &Span{Type: "text", Text: " ", HasText: true}, qedSpan("qed_open_square"))
		for slot := int64(1); slot <= 4; slot++ {
			e.slotBlocks[SlotKey{Owner: 75, Slot: slot, Page: 1}] = para
		}
		e.blocks = []*Block{display, para}
		e.attachQEDTagNumbers()
		if len(e.blocks) != 2 || e.blocks[0].ID != "d" || e.blocks[1].ID != "q" {
			t.Fatalf("unexpected block order: %+v", blockIDs(e.blocks))
		}
		if len(display.Content) != 2 || display.Content[1].Text != "(2)" {
			t.Fatalf("expected (2) attached to display, got %+v", display.Content)
		}
		if len(para.Content) != 1 || para.Content[0].Type != "symbol" {
			t.Fatalf("expected sole QED symbol in trailing paragraph, got %+v", para.Content)
		}
		for slot := int64(1); slot <= 3; slot++ {
			if e.slotBlocks[SlotKey{Owner: 75, Slot: slot, Page: 1}] != display {
				t.Fatalf("expected tag slot %d rebound to display", slot)
			}
		}
		if e.slotBlocks[SlotKey{Owner: 75, Slot: 4, Page: 1}] != para {
			t.Fatalf("expected QED symbol slot 4 kept on paragraph")
		}
	})

	t.Run("leading qed then tag moves tag before display and qed after", func(t *testing.T) {
		e := &Evidence{textStyles: testCatalog(textstyle.Catalog{})}
		para := &Block{ID: "q", Type: "paragraph", Entity: int64(2), Pages: []any{int64(1)}, Content: []*Span{qedSpan("qed_open_square")}}
		tagItem := &FlowItem{Text: "(1)", HasText: true, Space: "", HasSpace: true, Tag: true}
		requireReadingSuccess(t, e.appendText(para, tagItem, spanPaint{}, nil))
		display := &Block{ID: "d", Type: "display_math", Entity: int64(2), Pages: []any{int64(1)},
			Content: []*Span{{Type: "math", Formula: int64(2)}}}
		e.blocks = []*Block{para, display}
		e.attachQEDTagNumbers()
		if len(e.blocks) != 2 || e.blocks[0].ID != "d" || e.blocks[1].ID != "q" {
			t.Fatalf("unexpected block order: %+v", blockIDs(e.blocks))
		}
		if len(display.Content) != 2 || display.Content[0].Text != "(1)" {
			t.Fatalf("expected leading (1) on display, got %+v", display.Content)
		}
		if len(para.Content) != 1 || para.Content[0].Type != "symbol" {
			t.Fatalf("expected sole QED symbol in trailing paragraph, got %+v", para.Content)
		}
	})

	t.Run("trailing qed then tag stays intact", func(t *testing.T) {
		e := &Evidence{textStyles: testCatalog(textstyle.Catalog{})}
		display := &Block{ID: "d", Type: "display_math", Entity: int64(8), Pages: []any{int64(1)},
			Content: []*Span{{Type: "math", Formula: int64(3)}}}
		para := &Block{ID: "q", Type: "paragraph", Entity: int64(8), Pages: []any{int64(1)}, Content: []*Span{qedSpan("qed_open_square")}}
		requireReadingSuccess(t, e.appendText(para, &FlowItem{Text: "(1)", HasText: true, Space: " ", HasSpace: true, Tag: true}, spanPaint{}, nil))
		e.blocks = []*Block{display, para}
		e.attachQEDTagNumbers()
		if len(display.Content) != 1 || len(para.Content) != 2 {
			t.Fatalf("expected trailing [qed, tag] unchanged, got display=%+v para=%+v", display.Content, para.Content)
		}
	})
}
