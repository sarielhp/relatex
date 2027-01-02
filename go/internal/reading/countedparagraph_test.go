package reading

import "testing"

// A label on a counter of the author's own names the paragraph its number opens, and no other (books/0014).
func TestCountedParagraphBlocks(t *testing.T) {
	for _, row := range []struct {
		name, counter, number, text string
		want                        int
	}{
		{"the number opens the paragraph", "ProbPart", "B", "B. Here are the figures", 1},
		{"behind one word", "exer", "3", "Exercise 3. Show that", 1},
		{"another number", "ProbPart", "B", "A. Here are the figures", 0},
		{"the number begins a word", "ProbPart", "B", "Both figures", 0},
		{"behind two words", "exer", "3", "See exercise 3.", 0},
		{"a line of an algorithm", "ALC@unique", "2", "2: if", 0},
		{"a longer number", "exer", "3", "Exercise 31.", 0},
		{"a counter of LaTeX", "section", "3", "3. Show that", 0},
		{"no number", "exer", "", "Exercise", 0},
	} {
		e := &Evidence{
			input:  &StreamInput{FlowCandidates: []*FlowCandidate{{Group: "paragraph", Entity: int64(4), Seq: int64(9), Owner: int64(7)}}},
			blocks: []*Block{{ID: "p", Type: "paragraph", Owner: int64(7), Content: []*Span{{Type: "text", Text: row.text}}}},
		}
		label := &LabelRecord{Counter: row.counter, Number: row.number, Entity: int64(4), Seq: int64(8)}
		if got := e.countedParagraphBlocks(label); len(got) != row.want {
			t.Errorf("%s: %d blocks, want %d", row.name, len(got), row.want)
		}
	}
}

// The whole document is searched for a caption line of the counter's name: a heading has the whole name.
func TestNamedCaptionLineIsNoOtherHeading(t *testing.T) {
	for _, row := range []struct {
		kind, counter, text string
		want                int
	}{
		{"heading", "ProbPart", "PART I Key notions", 0},
		{"heading", "part", "PART I Key notions", 1},
		{"paragraph", "MYremark", "Remark I. Key notions", 1},
	} {
		e := &Evidence{input: &StreamInput{}, blocks: []*Block{{ID: "p", Type: row.kind, Content: []*Span{{Type: "text", Text: row.text}}}}}
		if got := e.namedCaptionLineBlocks(&LabelRecord{Counter: row.counter, Number: "I"}); len(got) != row.want {
			t.Errorf("%s of %s: %d blocks, want %d", row.text, row.counter, len(got), row.want)
		}
	}
}
