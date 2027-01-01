package notes

import (
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
)

func noteStream() []map[string]any {
	return []map[string]any{
		{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"notes-0.1", "printed-0.1"}},
		{"kind": "context", "entity": int64(9), "parent": int64(0), "role": "footnote", "seq": int64(2)},
		{"kind": "flow_candidate", "owner": int64(7), "seq": int64(1)},
		{"kind": "note", "type": "mark", "seq": int64(3), "source": "ordinary-footnote-hooks",
			"mark": int64(1), "number": "1", "label": "", "printed": map[string]any{"text": "1", "scripts": "^"}},
		{"kind": "note", "type": "body", "seq": int64(4), "source": "ordinary-footnote-hooks",
			"note": int64(1), "entity": int64(9), "parent": int64(0), "number": "1", "marks": []any{int64(1)},
			"printed": map[string]any{"text": "1", "scripts": "-"}},
	}
}

func bodyBlock(texts ...string) []map[string]any {
	content := []any{}
	for _, text := range texts {
		content = append(content, map[string]any{"type": "text", "text": text})
	}
	content[0].(map[string]any)["style"] = map[string]any{"font_name": "ptmr8t"}
	return []map[string]any{{"id": "b1", "type": "paragraph", "owner": int64(7), "entity": int64(9),
		"pages": []any{int64(1)}, "content": content}}
}

func projectNote(t *testing.T, blocks []map[string]any) map[string]any {
	t.Helper()
	report := projectFixture(t, newFixtureNotes(t, noteStream(), noteTree()), blocks)
	notes := report["notes"].([]any)
	if len(notes) != 1 {
		t.Fatalf("notes = %d, want 1", len(notes))
	}
	return notes[0].(map[string]any)
}

// The printed mark a class sets as plain text becomes the note's label, as the hooks' note_number
// span does for the agreeing classes; the body keeps the text after it.
func TestProjectSplitsThePrintedMarkOutOfTheBody(t *testing.T) {
	blocks := bodyBlock("1. This manifesto", " was in German.")
	note := projectNote(t, blocks)
	labels := note["labels"].([]any)
	if len(labels) != 1 {
		t.Fatalf("labels = %v, want one", labels)
	}
	label := labels[0].(map[string]any)
	if label["text"].(string) != "1" || label["block"] != "b1" {
		t.Errorf("label = %v, want text 1 in b1", label)
	}
	if style, ok := label["style"].(map[string]any); !ok || style["font_name"] != "ptmr8t" {
		t.Errorf("the label keeps the mark's style: %v", label["style"])
	}
	content := blocks[0]["content"].([]any)
	if got := content[0].(map[string]any)["text"].(string); got != ". This manifesto" {
		t.Errorf("body text = %q, want the text after the mark", got)
	}
	if got := content[1].(map[string]any)["text"].(string); got != " was in German." {
		t.Errorf("the rest of the body changed: %q", got)
	}
}

// A body opening with a number that only starts with the printed mark keeps its text ("10", mark "1").
func TestProjectKeepsANumberThatStartsWithTheMark(t *testing.T) {
	blocks := bodyBlock("10 people answered", " the survey.")
	note := projectNote(t, blocks)
	if labels := note["labels"].([]any); len(labels) != 0 {
		t.Errorf("labels = %v, want none", labels)
	}
	if got := blocks[0]["content"].([]any)[0].(map[string]any)["text"].(string); got != "10 people answered" {
		t.Errorf("body text = %q, want it unchanged", got)
	}
}

// A body that does not open with the printed mark keeps its text and has no label.
func TestProjectKeepsABodyThatDoesNotOpenWithItsMark(t *testing.T) {
	blocks := bodyBlock("The object in an RDF triple", " is a subject.")
	note := projectNote(t, blocks)
	if labels := note["labels"].([]any); len(labels) != 0 {
		t.Errorf("labels = %v, want none", labels)
	}
	if got := blocks[0]["content"].([]any)[0].(map[string]any)["text"].(string); got != "The object in an RDF triple" {
		t.Errorf("body text = %q, want it unchanged", got)
	}
}

// printedMarkStream is noteStream with the note's printed mark set to text.
func printedMarkStream(text string) []map[string]any {
	records := noteStream()
	records[3]["printed"] = map[string]any{"text": text, "scripts": "^"}
	records[4]["printed"] = map[string]any{"text": text, "scripts": "-"}
	return records
}

func projectPrintedNote(t *testing.T, mark string, blocks []map[string]any) map[string]any {
	t.Helper()
	area := newFixtureNotes(t, printedMarkStream(mark), noteTree())
	report := projectFixture(t, area, blocks)
	notes := report["notes"].([]any)
	if len(notes) != 1 {
		t.Fatalf("notes = %d, want 1", len(notes))
	}
	return notes[0].(map[string]any)
}

// A letter mark does not split a word that only starts with it: mark "a" with body "and ...", mark
// "I" with body "In ...".
func TestProjectKeepsAWordThatStartsWithALetterMark(t *testing.T) {
	for _, test := range []struct{ mark, text string }{{"a", "and then"}, {"I", "In the beginning"}} {
		blocks := bodyBlock(test.text, " the rest.")
		note := projectPrintedNote(t, test.mark, blocks)
		if labels := note["labels"].([]any); len(labels) != 0 {
			t.Errorf("mark %q: labels = %v, want none", test.mark, labels)
		}
		if got := blocks[0]["content"].([]any)[0].(map[string]any)["text"].(string); got != test.text {
			t.Errorf("mark %q: body text = %q, want it unchanged", test.mark, got)
		}
	}
}

// A letter mark followed by a space still becomes the label.
func TestProjectSplitsALetterMarkBeforeASpace(t *testing.T) {
	blocks := bodyBlock("a note", " follows.")
	note := projectPrintedNote(t, "a", blocks)
	labels := note["labels"].([]any)
	if len(labels) != 1 || labels[0].(map[string]any)["text"].(string) != "a" {
		t.Fatalf("labels = %v, want the mark a", labels)
	}
	if got := blocks[0]["content"].([]any)[0].(map[string]any)["text"].(string); got != " note" {
		t.Errorf("body text = %q, want the text after the mark", got)
	}
}

// A letter mark set in a span of its own (a superscript "a" before "See") is still the label.
func TestProjectSplitsALetterMarkInItsOwnSpan(t *testing.T) {
	blocks := bodyBlock("a", "See the rest.")
	note := projectPrintedNote(t, "a", blocks)
	labels := note["labels"].([]any)
	if len(labels) != 1 || labels[0].(map[string]any)["text"].(string) != "a" {
		t.Fatalf("labels = %v, want the mark a", labels)
	}
	if got := blocks[0]["content"].([]any)[0].(map[string]any)["text"].(string); got != "See the rest." {
		t.Errorf("body text = %q, want the text after the mark", got)
	}
}

// The mark may start after a whitespace-only span: the label keeps the style of the span the mark
// starts in, not the unstyled whitespace span's.
func TestProjectLabelKeepsTheStyleOfTheSpanStartingTheMark(t *testing.T) {
	blocks := []map[string]any{{"id": "b1", "type": "paragraph", "owner": int64(7), "entity": int64(9),
		"pages": []any{int64(1)}, "content": []any{
			map[string]any{"type": "text", "text": " "},
			map[string]any{"type": "text", "text": "1. rest", "style": map[string]any{"font_name": "ptmr8t"}},
		}}}
	note := projectNote(t, blocks)
	labels := note["labels"].([]any)
	if len(labels) != 1 {
		t.Fatalf("labels = %v, want one", labels)
	}
	if style, ok := labels[0].(map[string]any)["style"].(map[string]any); !ok || style["font_name"] != "ptmr8t" {
		t.Errorf("the label keeps the mark's span style: %v", labels[0].(map[string]any)["style"])
	}
}

// mathBody is a body block opening with a formula occurrence m1 (formula 5) whose MathML is mathml.
func mathBody(mathml string) ([]map[string]any, []map[string]any) {
	records := append(noteStream(), map[string]any{"kind": "math", "formula": int64(5), "mathml": mathml})
	content := []any{map[string]any{"type": "math", "formula": int64(5), "occurrence": "m1"},
		map[string]any{"type": "text", "text": " https://example.org/data"}}
	return records, []map[string]any{{"id": "b1", "type": "paragraph", "owner": int64(7), "entity": int64(9),
		"pages": []any{int64(1)}, "content": content}}
}

// A mark the class sets as a raised formula ({}^1) whose text is exactly the printed mark becomes the
// note's label, which owns the formula occurrence: TeX typeset it, so the document keeps it (papers2/0417).
func TestProjectSplitsAPrintedMarkSetAsAFormula(t *testing.T) {
	records, blocks := mathBody(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mn>1</mn></msup></math>`)
	area := newFixtureNotes(t, records, noteTree())
	notes := projectFixture(t, area, blocks)["notes"].([]any)
	labels := notes[0].(map[string]any)["labels"].([]any)
	if len(labels) != 1 || labels[0].(map[string]any)["text"].(string) != "1" || labels[0].(map[string]any)["occurrence"] != "m1" {
		t.Fatalf("labels = %v, want the mark 1 owning m1", labels)
	}
	content := blocks[0]["content"].([]any)
	if len(content) != 1 || content[0].(map[string]any)["text"].(string) != " https://example.org/data" {
		t.Errorf("body = %v, want the text after the formula", content)
	}
}

// A formula opening the body that prints another text than the mark (a dagger, or the mark with more)
// stays in the body (papers3/0629: printed 1, the body opens with a dagger).
func TestProjectKeepsAFormulaThatIsNotThePrintedMark(t *testing.T) {
	for _, mathml := range []string{`<math><mi>†</mi></math>`, `<math><msup><mrow/><mn>12</mn></msup></math>`,
		`<math><mi>x</mi><mo>=</mo><mn>1</mn></math>`} {
		records, blocks := mathBody(mathml)
		area := newFixtureNotes(t, records, noteTree())
		notes := projectFixture(t, area, blocks)["notes"].([]any)
		if labels := notes[0].(map[string]any)["labels"].([]any); len(labels) != 0 {
			t.Errorf("%s: labels = %v, want none", mathml, labels)
		}
		if content := blocks[0]["content"].([]any); len(content) != 2 {
			t.Errorf("%s: body = %v, want it unchanged", mathml, content)
		}
	}
}

func newFixtureNotes(t *testing.T, records []map[string]any, tree []printtree.Entity) *Notes {
	t.Helper()
	data, err := DecodeStreamData(records)
	if err != nil {
		t.Fatal(err)
	}
	n, err := NewTyped(data, tree)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func projectFixture(t *testing.T, area *Notes, blocks []map[string]any) map[string]any {
	t.Helper()
	var styles StyleRecords
	input := make([]*Block, len(blocks))
	for i, raw := range blocks {
		block := &Block{ID: raw["id"].(string), Type: raw["type"].(string), Entity: raw["entity"].(int64)}
		block.Owner, block.HasOwner = raw["owner"].(int64)
		for _, item := range raw["content"].([]any) {
			span := item.(map[string]any)
			block.Content = append(block.Content, fixtureSpan(span, &styles))
		}
		input[i] = block
	}
	report, err := area.ProjectTyped(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range area.MainBlocksTyped() {
		writeFixtureBlock(blocks[block.InputIndex()], block)
	}
	return styles.ReportRecord(report, func(block *Block) map[string]any {
		return writeFixtureBlock(blocks[block.InputIndex()], block)
	})
}

func fixtureSpan(raw map[string]any, styles *StyleRecords) *Span {
	span := &Span{Type: raw["type"].(string)}
	span.Text, _ = raw["text"].(string)
	style, hasStyle := raw["style"]
	span.Style, span.HasStyle = styles.Intern(style), hasStyle
	span.Note, span.HasNote = raw["note"].(int64)
	span.Mark, span.HasMark = raw["mark"].(int64)
	span.Formula, _ = raw["formula"].(int64)
	span.Occurrence, span.HasOccurrence = raw["occurrence"].(string)
	return span
}

func writeFixtureBlock(raw map[string]any, block *Block) map[string]any {
	old := raw["content"].([]any)
	content := make([]any, len(block.Content))
	for i, span := range block.Content {
		record := old[span.InputIndex()].(map[string]any)
		ApplySpanRecord(record, span)
		content[i] = record
	}
	raw["content"] = content
	return raw
}

// revtex4 sets an author's note in the bibliography, where the collector records the body's mark as
// "[1]" (papers6/0637): the mark is what the calls printed and the body opens with.
func TestProjectReadsABracketedMarkAsTheCallsMark(t *testing.T) {
	bracketed := func(call string) []map[string]any {
		stream := noteStream()
		stream[3]["printed"] = map[string]any{"text": call, "scripts": "^"}
		stream[4]["printed"] = map[string]any{"text": "[1]", "scripts": "---"}
		return stream
	}
	for _, test := range []struct {
		name, call, body, number string
		labels                   int
	}{
		{"the body opens with the mark", "1", "1 Currently at", "1", 1},
		{"the body opens with other words", "1", "Currently at", "[1]", 0},
		{"the call printed another mark", "2", "1 Currently at", "[1]", 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			report := projectFixture(t, newFixtureNotes(t, bracketed(test.call), noteTree()), bodyBlock(test.body))
			note := report["notes"].([]any)[0].(map[string]any)
			if labels := note["labels"].([]any); len(labels) != test.labels || note["number"] != test.number {
				t.Errorf("labels = %v, number = %v, want %d and %q", labels, note["number"], test.labels, test.number)
			}
		})
	}
}
