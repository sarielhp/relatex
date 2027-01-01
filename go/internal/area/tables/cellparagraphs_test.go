package tables

import "testing"

// paragraphCell is a reading whose cell 1 is of the kind, with one block for each span; the display block holds a formula.
func paragraphCell(kind string, display int, texts ...string) (*rich, []*Span, map[*Span]int) {
	e := &rich{origins: map[*Span]*SpanOrigin{}, cells: map[string]*CellDecl{key(int64(1)): {ID: int64(1), Kind: kind}}}
	content, blocks := []*Span{}, map[*Span]int{}
	for index, text := range texts {
		sp := plainSpan(e, text)
		content, blocks[sp] = append(content, sp), index
		e.blocks = append(e.blocks, &Block{Content: []*Span{sp}, Display: index == display})
	}
	return e, content, blocks
}

// Each \par of a p cell starts a paragraph of the cell, with a space between it and the one before (papers3/0640: "Matrices 4 × 4."
// over "16 parameters.").
func TestParagraphsOfAParagraphCellStayApart(t *testing.T) {
	e, content, blocks := paragraphCell("p", -1, "Matrices.", "16 parameters.", "Third.")
	apart := e.paragraphsApart(content, blocks)
	want := `[{"range":[0,2],"type":"paragraph"},{"range":[2,4],"type":"paragraph"},{"range":[4,5],"type":"paragraph"}]`
	if got := ranges(e.cellBlocks(apart, nil)); got != want {
		t.Fatalf("blocks = %s, want %s", got, want)
	}
	if apart[1].Text != " " || apart[1].LineBreak {
		t.Fatalf("a space stands between two paragraphs, got %+v", apart[1])
	}
}

// A displayed formula and the text after it belong to the paragraph around them.
func TestADisplayedFormulaStartsNoParagraph(t *testing.T) {
	e, content, blocks := paragraphCell("m", 1, "Before", "a = b", "and after.")
	if got := e.cellBlocks(e.paragraphsApart(content, blocks), nil); got != nil {
		t.Fatalf("one paragraph has blocks %s", ranges(got))
	}
}

// Boxes set in a cell of an l, c or r column may stand side by side: their blocks are no paragraphs of the cell; a line break parts their words.
func TestBoxesOfALineCellStartNoParagraph(t *testing.T) {
	e, content, blocks := paragraphCell("l", -1, "One.", "Two.")
	if got := e.paragraphsApart(content, blocks); len(got) != 3 || !got[1].LineBreak || e.origin(got[2]).ParagraphStart {
		t.Fatalf("a line cell has a paragraph start: %v", got)
	}
}
