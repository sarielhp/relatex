package reading

import "testing"

func punctuationItem(text, space string) map[string]any {
	return map[string]any{"type": "text", "style": int64(16), "space": space, "text": text}
}

func punctuationItems(text string, spaceBeforeDot string) []any {
	items := make([]any, 0, len(text)+1)
	for _, char := range text {
		items = append(items, punctuationItem(string(char), ""))
	}
	return append(items, punctuationItem(".", spaceBeforeDot))
}

func punctuationCandidate(records []map[string]any, text string) []map[string]any {
	var glyphs int64
	if items, ok := records[len(records)-1]["items"].([]any); ok {
		glyphs = int64(len(items))
	}
	return append(records, map[string]any{
		"kind": "candidate", "seq": int64(17), "glyphs": glyphs, "text": text,
	})
}

func TestReadingDropsACancelledPunctuationSpace(t *testing.T) {
	records := punctuationCandidate(thinRecords(punctuationItems("Notation", " ")), "Notation.")
	input, err := DecodeStream(records)
	if err != nil {
		t.Fatal(err)
	}
	item := input.FlowCandidates[0].Items[len(input.FlowCandidates[0].Items)-1]
	if item.Space != "" {
		t.Fatalf("punctuation space kept: %q", item.Space)
	}
	e := &Evidence{textStyles: input.styles}
	block := &Block{}
	for _, item := range input.FlowCandidates[0].Items {
		requireReadingSuccess(t, e.appendText(block, item, spanPaint{}, nil))
	}
	if len(block.Content) != 1 || block.Content[0].Text != "Notation." {
		t.Fatalf("reading spans: %+v", encodeBlocksSlice([]*Block{block})[0]["content"])
	}
}

// A comma's owner starts a new box after a reference, so the paragraph's glue before the comma
// stays on the comma's item while the box's candidate text has no space: the reading drops it.
func TestReadingDropsASpaceABoxInheritsBeforePunctuation(t *testing.T) {
	records := punctuationCandidate(thinRecords([]any{punctuationItem(",", " ")}), ", ")
	input, err := DecodeStream(records)
	if err != nil {
		t.Fatal(err)
	}
	item := input.FlowCandidates[0].Items[0]
	if item.Space != "" {
		t.Fatalf("inherited punctuation space kept: %q", item.Space)
	}
	e := &Evidence{textStyles: input.styles}
	block := &Block{}
	for _, item := range input.FlowCandidates[0].Items {
		requireReadingSuccess(t, e.appendText(block, item, spanPaint{}, nil))
	}
	if len(block.Content) != 1 || block.Content[0].Text != "," {
		t.Fatalf("reading spans: %+v", encodeBlocksSlice([]*Block{block})[0]["content"])
	}
}

func TestCancelledPunctuationSpaces(t *testing.T) {
	cases := []struct {
		name      string
		items     []*FlowItem
		candidate string
		want      int
	}{
		{"empty number glue", textItems("Notation", ".", " "), "Notation.", 1},
		{"the candidate keeps a space", textItems("Notation", ".", " "), "Notation .", 0},
		{"the texts differ", textItems("Notation", ".", " "), "Notation!", 0},
		{"a punctuation that opens", textItems("word", "(", " "), "word(", 0},
		{"a previous mark is no word", textItems("=", ".", " "), "=.", 0},
		{"the item sets no space", textItems("Notation", ".", ""), "Notation.", 0},
		{"a mark opens a box that inherits a space", textItems("", ",", " "), ", ", 1},
		{"the candidate opens with the box's own space", textItems("", ",", " "), " ,", 0},
		{"an opening mark keeps the space a box inherits", textItems("", "(", " "), "(", 0},
		{"the texts differ at the box start", textItems("", ",", " "), "; ", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := cancelledPunctuationSpaces(tc.items, tc.candidate)
			if len(got) != tc.want {
				t.Fatalf("drops: %v, want %d", got, tc.want)
			}
		})
	}
}

func textItems(prefix, mark, space string) []*FlowItem {
	items := make([]*FlowItem, 0, len(prefix)+1)
	for _, char := range prefix {
		items = append(items, &FlowItem{Type: "text", Text: string(char), HasText: true})
	}
	return append(items, &FlowItem{Type: "text", Text: mark, HasText: true, Space: space, HasSpace: true})
}
