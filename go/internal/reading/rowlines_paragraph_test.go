package reading

import "testing"

// boxParagraphs is a paragraph being read that TeX read again with the text around it: another paragraph of the box
// starts at its item 3.
func boxParagraphs() (*Evidence, *FlowCandidate, *Block) {
	e := testEvidence(nil, nil)
	owner := &FlowCandidate{Owner: int64(7), Entity: int64(0), Role: "paragraph", Group: "paragraph"}
	block := &Block{ID: "b1", Type: "paragraph", Content: []*Span{{Type: "text", Text: "Too noble", HasText: true}}}
	part := e.readingPartition(owner)
	e.lastBlocks[part] = block
	e.lastKeys[part] = blockKey{owner: int64(7)}
	e.paragraphStarts[ruleKey{int64(7), int64(3)}] = paragraphLine
	return e, owner, block
}

// The lines of an \epigraph, each a paragraph of its box, read as lines (books/0004: they ran together).
func TestAParagraphInsideAParagraphStartsALine(t *testing.T) {
	e, owner, block := boxParagraphs()
	for range 2 {
		e.breakParagraph(owner, &FlowItem{Type: "text"}, 3)
	}
	if len(block.Content) != 2 || !block.Content[1].LineBreak || block.Content[1].Text != " " {
		t.Errorf("want the text and one line break, got %+v", block.Content)
	}
}

// No break where TeX broke the line itself, beside a picture, in a table, a heading or code, inside a formula, at the
// start of the block, or after a block of another paragraph.
func TestNoLineWithoutAParagraphOfWords(t *testing.T) {
	cases := map[string]func(*Evidence, *FlowCandidate, *Block, *FlowItem) int64{
		"a line TeX broke": func(*Evidence, *FlowCandidate, *Block, *FlowItem) int64 { return 4 },
		"a picture": func(_ *Evidence, _ *FlowCandidate, _ *Block, item *FlowItem) int64 {
			item.Type = "image"
			return 3
		},
		"words after a picture": func(_ *Evidence, _ *FlowCandidate, block *Block, _ *FlowItem) int64 {
			block.Content[0] = &Span{Type: "image"}
			return 3
		},
		"a table": func(e *Evidence, _ *FlowCandidate, _ *Block, _ *FlowItem) int64 {
			e.activeTable = int64(1)
			return 3
		},
		"words after a table": func(e *Evidence, _ *FlowCandidate, block *Block, _ *FlowItem) int64 {
			e.origins[block.Content[0]] = &SpanOrigin{Table: int64(1), HasTable: true}
			return 3
		},
		"a heading": func(_ *Evidence, owner *FlowCandidate, _ *Block, _ *FlowItem) int64 {
			owner.Role = "section"
			return 3
		},
		"code": func(_ *Evidence, owner *FlowCandidate, _ *Block, _ *FlowItem) int64 {
			owner.Role = "code"
			return 3
		},
		"an open formula": func(e *Evidence, _ *FlowCandidate, _ *Block, _ *FlowItem) int64 {
			e.pending = &pendingMath{}
			return 3
		},
		"a blank start": func(_ *Evidence, _ *FlowCandidate, block *Block, _ *FlowItem) int64 {
			block.Content[0].Text = " "
			return 3
		},
		"another paragraph's block": func(e *Evidence, owner *FlowCandidate, _ *Block, _ *FlowItem) int64 {
			e.lastKeys[e.readingPartition(owner)] = blockKey{owner: int64(6)}
			return 3
		},
	}
	for name, setup := range cases {
		e, owner, block := boxParagraphs()
		item := &FlowItem{Type: "text"}
		slot := setup(e, owner, block, item)
		e.breakParagraph(owner, item, slot)
		if len(block.Content) != 1 {
			t.Errorf("%s: want no break, got %+v", name, block.Content)
		}
	}
}
