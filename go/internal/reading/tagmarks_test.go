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
