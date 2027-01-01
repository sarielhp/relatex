package reading

import (
	"strings"
	"testing"
)

// A second paragraph of a heading's title box continues the heading (decision 126: slides/0007,
// slides/0020, an IEEEtran appendix's mark and title); a paragraph of another entity, a body
// paragraph or an empty heading block opens its own block.
func TestHeadingTitleParagraphsContinueTheHeading(t *testing.T) {
	heading := &Block{ID: "b4", Type: "section", Entity: int64(23),
		Content: []*Span{{Type: "text", Text: "Early-exercise boundary", HasText: true}}}
	line := &FlowCandidate{Owner: int64(9), Role: "section", Entity: int64(23)}
	if !headingContinues(heading, line) {
		t.Fatal("a title box's next paragraph continues its heading")
	}
	for _, owner := range []*FlowCandidate{
		{Owner: int64(9), Role: "section", Entity: int64(24)},
		{Owner: int64(9), Role: "paragraph", Entity: int64(23)},
	} {
		if headingContinues(heading, owner) {
			t.Errorf("%+v must open a block of its own", owner)
		}
	}
	if headingContinues(&Block{Type: "section", Entity: int64(23)}, line) ||
		headingContinues(&Block{Type: "paragraph", Entity: int64(23), Content: []*Span{{}}}, line) {
		t.Error("only a heading block with text is continued")
	}
}

// The heading's lines meet at a line-break span of one space, which later text never joins: a
// beamer frame title broken with \\, a frame title and its subtitle, and an IEEEtran appendix's
// mark and title each read as one heading with a space between the lines.
func TestHeadingLinesMeetAtALineBreak(t *testing.T) {
	for _, lines := range [][2]string{
		{"Early-exercise boundary", "– American call"},
		{"Black–Scholes", "The pricing formula"},
		{"Appendix A", "Proof"},
	} {
		e := &Evidence{}
		block := &Block{Content: []*Span{{Type: "text", Text: lines[0], HasText: true}, lineBreak()}}
		requireReadingSuccess(t, e.appendText(block, &FlowItem{Type: "text", Text: lines[1], HasText: true, Space: "", HasSpace: true}, spanPaint{}, nil))
		if len(block.Content) != 3 {
			t.Fatalf("the next line opens a span of its own, got %v", block.Content)
		}
		if brk := block.Content[1]; brk.Text != " " || !brk.LineBreak {
			t.Errorf("the break is one space marked line_break, got %+v", brk)
		}
		var text strings.Builder
		for _, span := range block.Content {
			text.WriteString(span.Text)
		}
		if got := text.String(); got != lines[0]+" "+lines[1] {
			t.Errorf("the heading reads %q", got)
		}
	}
	// A one-line heading's words join as before.
	e := &Evidence{}
	block := &Block{Content: []*Span{{Type: "text", Text: "Intro", HasText: true}}}
	requireReadingSuccess(t, e.appendText(block, &FlowItem{Type: "text", Text: "duction", HasText: true, Space: "", HasSpace: true}, spanPaint{}, nil))
	if len(block.Content) != 1 || block.Content[0].Text != "Introduction" {
		t.Errorf("a one-line heading is one span, got %v", block.Content)
	}
}

// promoteHeadingCopies promotes only shipped paragraphs (never non-paragraph roles such as
// captions), and marks the heading entity present so duplicate unshipped copies cannot promote a
// second paragraph.
func TestPromoteHeadingCopiesRequiresParagraphAndMarksPresent(t *testing.T) {
	textItems := func(s string) []*FlowItem {
		return []*FlowItem{{Type: "text", Text: s, HasText: true, Space: "", HasSpace: true}}
	}
	e := testEvidence(nil, nil)
	e.input.Contexts = []ContextRecord{
		{Entity: int64(10), Parent: int64(1)},
		{Entity: int64(11), Parent: int64(10)},
	}
	e.input.FlowOccurrences = []FlowOccurrence{
		{Owner: int64(3)},
		{Owner: int64(4)},
		{Owner: int64(5)},
	}
	// Two unshipped measured heading copies for entity 10.
	measured1 := &FlowCandidate{Owner: int64(1), Role: "section", Entity: int64(10), Items: textItems("Frame Title")}
	measured2 := &FlowCandidate{Owner: int64(2), Role: "section", Entity: int64(10), Items: textItems("Frame Title")}
	// Shipped flows under heading context 10: a non-paragraph caption, then two paragraphs.
	caption := &FlowCandidate{Owner: int64(3), Role: "caption", Entity: int64(11), Items: textItems("Frame Title")}
	firstPara := &FlowCandidate{Owner: int64(4), Role: "paragraph", Entity: int64(11), Items: textItems("Frame Title")}
	secondPara := &FlowCandidate{Owner: int64(5), Role: "paragraph", Entity: int64(11), Items: textItems("Frame Title")}
	for _, flow := range []*FlowCandidate{measured1, measured2, caption, firstPara, secondPara} {
		e.owners.Set(flow.Owner, flow)
	}

	e.promoteHeadingCopies()

	if caption.Role != "caption" || caption.Entity != int64(11) {
		t.Errorf("non-paragraph role was promoted: role=%q entity=%v", caption.Role, caption.Entity)
	}
	if firstPara.Role != "section" || firstPara.Entity != int64(10) {
		t.Errorf("first paragraph not promoted: role=%q entity=%v", firstPara.Role, firstPara.Entity)
	}
	if secondPara.Role != "paragraph" || secondPara.Entity != int64(11) {
		t.Errorf("duplicate paragraph was promoted: role=%q entity=%v", secondPara.Role, secondPara.Entity)
	}
}

// Decision 213: a paragraph TeX set in the title role goes on the title before it (papers/0144); one of the authors, or one of a table, does not.
func TestTheLinesOfATitleAreOneParagraph(t *testing.T) {
	words := func(owner int64) *FlowCandidate {
		return &FlowCandidate{Owner: owner, Role: "paragraph", Items: []*FlowItem{{Type: "text", Text: "Two"}, {Type: "text", Text: "words"}}}
	}
	e := newTestEvidence(t, append(roleStream(), roleFact("title", span(1, 2), span(2, 2))), nil, nil)
	first, second, author := words(1), words(2), words(3)
	for _, owner := range []*FlowCandidate{first, second, author} {
		e.owners.Set(owner.Owner, owner)
	}
	title := &Block{Type: "paragraph", Content: []*Span{{Type: "text", Text: "First words"}}}
	if !e.titleContinues(title, int64(1), second) {
		t.Error("the second line of a title opens a paragraph of its own")
	}
	if e.titleContinues(title, int64(2), author) || e.titleContinues(title, int64(3), second) {
		t.Error("the authors were joined to the title")
	}
	if e.titleContinues(&Block{Type: "paragraph", Content: []*Span{{Type: "table_grid"}}}, int64(1), second) {
		t.Error("a line was joined to a table")
	}
}
