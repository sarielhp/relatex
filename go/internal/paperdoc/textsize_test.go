package paperdoc

import "testing"

func TestOnlyAFormulaHasAPrintedSize(t *testing.T) {
	for name, test := range map[string]struct {
		node    map[string]any
		refused bool
	}{
		"a formula":      {map[string]any{"type": "math", "text_size_sp": int64(327680)}, false},
		"no size":        {map[string]any{"type": "paragraph"}, false},
		"a paragraph":    {map[string]any{"type": "paragraph", "text_size_sp": int64(327680)}, true},
		"a size of zero": {map[string]any{"type": "math", "text_size_sp": int64(0)}, true},
	} {
		refused := func() (failed bool) {
			defer func() { failed = recover() != nil }()
			validateTextSize(NodeFromMap(test.node))
			return false
		}()
		if refused != test.refused {
			t.Errorf("%s: refused %v", name, refused)
		}
	}
}

func TestASpaceHasNoLettersForAFormula(t *testing.T) {
	text := func(words string, size int64) *Span {
		return &Span{Type: "text", Text: &words, Style: &Style{SizeSP: &size}}
	}
	for name, test := range map[string]struct {
		content       []*Span
		before, after int64
	}{
		"a space of the subscript's font": {[]*Span{text("words", 9), {Type: "math"}, text(" ", 6), text("mJy", 9)}, 9, 9},
		"words of another size behind":    {[]*Span{text("I", 9), {Type: "math"}, text(" ", 9), text("NTRODUCTION", 6)}, 9, 6},
		"a page number at the edge":       {[]*Span{text("1.2 On", 8), {Type: "math"}, {Type: "text", Text: new("  ")}, text("2", 9)}, 8, 0},
		"words only beyond the gap":       {[]*Span{{Type: "text", Text: new("  ")}, {Type: "math"}, {Type: "text", Text: new("  ")}, text("2", 9)}, 0, 9},
		"nothing but spaces":              {[]*Span{{Type: "math"}, {Type: "math"}, text(" ", 9), {Type: "math"}}, 0, 9},
	} {
		if before, after := TextSizesBeside(test.content, 1); before != test.before || after != test.after {
			t.Errorf("%s: %d, %d", name, before, after)
		}
	}
}
