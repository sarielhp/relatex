package reading

import "testing"

func textBlock(id, kind string, entity any, texts ...string) *Block {
	spans := make([]*Span, 0, len(texts))
	for _, text := range texts {
		spans = append(spans, &Span{Type: "text", Text: text, HasText: true})
	}
	return &Block{ID: id, Type: kind, Entity: entity, Pages: []any{int64(1)}, Content: spans}
}

// withMath appends an inline formula and then the closing text to a block.
func withMath(block *Block, closing string) *Block {
	block.Content = append(block.Content,
		&Span{Type: "math", Formula: int64(7)},
		&Span{Type: "text", Text: closing, HasText: true})
	return block
}

func blockIDs(blocks []*Block) []string {
	ids := []string{}
	for _, block := range blocks {
		ids = append(ids, block.ID)
	}
	return ids
}

func TestAttachEquationNumbers(t *testing.T) {
	cases := map[string]struct {
		blocks []*Block
		want   []string
		first  string
	}{
		"trailing number": {[]*Block{textBlock("p", "paragraph", int64(9), "Text"), textBlock("d", "display_math", int64(1), "x"),
			textBlock("n", "paragraph", int64(1), "(1.2)")}, []string{"p", "d"}, "x"},
		"leading number": {[]*Block{textBlock("n", "paragraph", int64(1), "(", "3", ")"), textBlock("d", "display_math", int64(1), "x")},
			[]string{"d"}, "("},
		"another entity": {[]*Block{textBlock("d", "display_math", int64(1), "x"), textBlock("n", "paragraph", int64(2), "(1)")},
			[]string{"d", "n"}, "x"},
		"prose in parentheses": {[]*Block{textBlock("d", "display_math", int64(1), "x"), textBlock("n", "paragraph", int64(1), "(see above)")},
			[]string{"d", "n"}, "x"},
		// \tag{$A$} and \tag{NLS$_a$}: the tag reads as text and inline formulas (papers2/0431, papers4/1172).
		"math tag": {[]*Block{withMath(textBlock("n", "paragraph", int64(1), "("), ")"), textBlock("d", "display_math", int64(1), "x")},
			[]string{"d"}, "("},
		"text and math tag": {[]*Block{textBlock("d", "display_math", int64(1), "x"), withMath(textBlock("n", "paragraph", int64(1), "(NLS"), ")")},
			[]string{"d"}, "x"},
		"prose with a formula": {[]*Block{textBlock("d", "display_math", int64(1), "x"), withMath(textBlock("n", "paragraph", int64(1), "(for "), ")")},
			[]string{"d", "n"}, "x"},
		// The flow's placeholder for an unmodelled rule (an algorithm box's \hline) is no number.
		"a rule placeholder": {[]*Block{textBlock("d", "display_math", int64(1), "x"), textBlock("n", "paragraph", int64(1), " [rule]")},
			[]string{"d", "n"}, "x"},
	}
	for name, test := range cases {
		got := attachEquationNumbers(test.blocks, isEquationNumber)
		if ids := blockIDs(got); len(ids) != len(test.want) || (len(ids) > 0 && ids[len(ids)-1] != test.want[len(test.want)-1]) {
			t.Errorf("%s: blocks %v, want %v", name, ids, test.want)
			continue
		}
		display := got[len(got)-1]
		if first := display.Content[0].Text; display.ID == "d" && first != test.first {
			t.Errorf("%s: first span %q, want %q", name, first, test.first)
		}
	}
}
