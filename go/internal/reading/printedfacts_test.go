package reading

import (
	"regexp"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// factStream is a stream with printed-0.1 whose printed_fact diagnostics are facts.
func factStream(role string, facts ...map[string]any) []map[string]any {
	for _, fact := range facts {
		fact["code"], fact["role"] = "printed_fact", role
	}
	return noteStream(facts...)
}

// entityBlock is a reading block of entity holding text, then a formula.
func entityBlock(entity int64, text string) map[string]any {
	return map[string]any{"entity": entity, "content": []any{map[string]any{"type": "text", "text": text}, map[string]any{"type": "math"}}}
}

var testCaptionHead = regexp.MustCompile(`\A\p{L}+\.?\s*(?:[0-9]+|[IVXLCivxlc]+)\b`)

func TestShadowCaptionHeadsComparesTheFirstBlockOfEachCaption(t *testing.T) {
	records := factStream("caption_head",
		map[string]any{"entity": int64(2), "printed": printedField("Figure 1")},
		map[string]any{"entity": int64(3), "printed": printedField("TABLE II")},
		map[string]any{"entity": int64(4), "printed": printedField("Figure S1")},
		map[string]any{"entity": int64(5), "printed": printedField("Fig. 2")},
		map[string]any{"entity": int64(6), "printed": printedField("")},
		map[string]any{"entity": int64(7), "printed": map[string]any{"unobserved": "no probe"}},
		map[string]any{"entity": int64(8), "printed": map[string]any{"unobserved": "unnumbered"}},
		map[string]any{"entity": int64(10), "printed": printedField("(a)")},
		map[string]any{"entity": int64(11), "printed": printedField("Fig. 9")},
	)
	blocks := []map[string]any{
		entityBlock(2, "Figure 1: A plot."), entityBlock(2, "Second paragraph 9 of it."),
		entityBlock(3, "TABLE II  Results"), entityBlock(4, "Figure S1: Extra."),
		entityBlock(5, "Fig. 3. Wrong."), entityBlock(6, "No head here."), entityBlock(10, "(a) Left."),
	}
	shadow, ok := captionShadowFromRecords(records, blocks, func(text string) string {
		return testCaptionHead.FindString(strings.TrimSpace(text))
	})
	if !ok {
		t.Fatal("a stream with printed-0.1 is compared")
	}
	if shadow.Agree != 3 || shadow.Unread != 3 || shadow.SubLabels != 1 || shadow.NoBlock != 1 || shadow.Disagree != 1 || shadow.Unobserved != 1 {
		t.Errorf("counts %+v", shadow.Shadow)
	}
	message := shadow.Message()
	for _, want := range []string{`unread caption 4: printed "Figure S1"`, `disagree caption 5: derived "Fig. 3", printed "Fig. 2"`} {
		if !strings.Contains(message, want) {
			t.Errorf("message %q lacks %q", message, want)
		}
	}
}

func TestShadowTheoremHeadsReadsInlineMathAndReferencesInNotes(t *testing.T) {
	for _, test := range []struct {
		name, opening string
		middle        []any
		want          string
	}{
		{"math", " Definition 1 (", []any{map[string]any{"type": "math", "formula": int64(1)}, map[string]any{"type": "text", "text": "-contractible subgraph"}}, "Definition 1 (α-contractible subgraph)."},
		{"reference", " Exercise 4 (requires §", []any{map[string]any{"type": "reference", "text": "4.3"}}, "Exercise 4 (requires §4.3):"},
		{"plain", " Theorem 2 (Informal version", nil, "Theorem 2 (Informal version)."},
	} {
		t.Run(test.name, func(t *testing.T) {
			entity := int64(2)
			records := factStream("theorem_head", map[string]any{"entity": entity, "printed": printedField(test.want)})
			closing := ")."
			if test.name == "reference" {
				closing = "):"
			}
			spans := []any{map[string]any{"type": "text", "text": test.opening}}
			spans = append(spans, test.middle...)
			spans = append(spans, map[string]any{"type": "text", "text": closing + " Body."})
			block := map[string]any{"entity": entity, "content": spans}
			if test.name == "math" {
				records = append(records, map[string]any{"kind": "math", "formula": int64(1), "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝛼</mi></math>`})
			}
			records = append(records, map[string]any{"kind": "theorem", "type": "context", "entity": entity, "title": strings.Fields(test.want)[0]})
			shadow, ok := theoremShadowFromRecords(records, []map[string]any{block}, paperdoc.TheoremHead)
			if !ok || shadow.Agree != 1 || shadow.Disagree != 0 {
				t.Errorf("shadow: %+v, message %s", shadow.Shadow, shadow.Message())
			}
		})
	}
}

func TestShadowTheoremHeadsReadsTheFirstBlockInsideTheTheorem(t *testing.T) {
	records := factStream("theorem_head",
		map[string]any{"entity": int64(2), "printed": printedField("Theorem 1.1.")},
		map[string]any{"entity": int64(5), "printed": printedField("1.2 Lemma.")},
		map[string]any{"entity": int64(7), "printed": printedField("Remark 3.")},
		map[string]any{"entity": int64(9), "printed": map[string]any{"unobserved": "no probe"}},
	)
	records = append(records,
		map[string]any{"kind": "context", "entity": int64(2), "parent": int64(0)},
		map[string]any{"kind": "context", "entity": int64(3), "parent": int64(2)},
		map[string]any{"kind": "theorem", "type": "context", "entity": int64(2), "title": "Theorem"},
		map[string]any{"kind": "theorem", "type": "context", "entity": int64(5), "title": "Lemma"},
		map[string]any{"kind": "theorem", "type": "context", "entity": int64(7), "title": "Remark"},
		map[string]any{"kind": "theorem", "type": "context", "entity": int64(9), "title": "Claim"})
	blocks := []map[string]any{
		entityBlock(3, "Theorem 1.1. Body."), entityBlock(2, "Second paragraph."),
		entityBlock(5, "1.2 Lemma. Body."), entityBlock(7, "Remark 4. Body."),
	}
	head := func(text, title string) string {
		return regexp.MustCompile(`\A` + regexp.QuoteMeta(title) + ` [0-9.]+`).FindString(text)
	}
	shadow, ok := theoremShadowFromRecords(records, blocks, head)
	if !ok {
		t.Fatal("a stream with printed-0.1 is compared")
	}
	if shadow.Agree != 1 || shadow.Unread != 1 || shadow.Disagree != 1 || shadow.Unobserved != 1 {
		t.Errorf("counts %+v (%s)", shadow.Shadow, shadow.Message())
	}
}

// A theorem context without a title (beamer's untitled blocks, slides/0019) is a theorem with no name: its head is
// unread, and the comparison never stops the conversion.
func TestShadowTheoremHeadsReadsAnUntitledTheoremAsUnread(t *testing.T) {
	records := factStream("theorem_head", map[string]any{"entity": int64(2), "printed": printedField("Theorem 1.")})
	records = append(records, map[string]any{"kind": "context", "entity": int64(2), "parent": int64(0)},
		map[string]any{"kind": "theorem", "type": "context", "entity": int64(2)})
	shadow, ok := theoremShadowFromRecords(records, []map[string]any{entityBlock(2, "Theorem 1. Body.")}, paperdoc.TheoremHead)
	if !ok || shadow.Unread != 1 || shadow.Agree != 0 || shadow.Disagree != 0 {
		t.Errorf("counts %+v (%s)", shadow.Shadow, shadow.Message())
	}
}

func TestCountFactSortsDisagreementsByPrefix(t *testing.T) {
	var shadow Shadow
	shadow.countFact("caption 1", "Figure 1", "Figure 1.1")
	shadow.countFact("caption 2", "Figure 2", "Figure 2.1")
	shadow.countFact("theorem 3", "Theorem 2 (Informal).", "Theorem 2")
	shadow.countFact("caption 4", "Fig. 3", "Fig. 2")
	if shadow.Disagree != 4 || shadow.Short != 2 || shadow.Long != 1 {
		t.Errorf("counts %+v", shadow)
	}
	if len(shadow.Examples) != 3 {
		t.Errorf("one example of each prefix kind and the others: %q", shadow.Examples)
	}
}

func TestShadowHeadingNumbersReadsTheNumberOpeningTheHeading(t *testing.T) {
	records := factStream("heading_number",
		map[string]any{"entity": int64(2), "printed": printedField("1")},
		map[string]any{"entity": int64(3), "printed": printedField("I.")},
		map[string]any{"entity": int64(4), "printed": printedField("2.1")},
		map[string]any{"entity": int64(5), "printed": printedField("§3")},
		map[string]any{"entity": int64(6), "printed": map[string]any{"unobserved": "unnumbered"}},
		map[string]any{"entity": int64(7), "printed": map[string]any{"unobserved": "no probe"}},
		map[string]any{"entity": int64(8), "printed": printedField("3")},
		map[string]any{"entity": int64(9), "printed": printedField("1)")},
		map[string]any{"entity": int64(10), "printed": printedField("a)")},
		map[string]any{"entity": int64(11), "printed": printedField("(iv)")},
		map[string]any{"entity": int64(12), "printed": printedField("4")},
	)
	blocks := []map[string]any{
		entityBlock(2, "1 Introduction"), entityBlock(3, "I. Results"), entityBlock(4, "2.2 Setting"),
		entityBlock(5, "§3 Methods"), entityBlock(6, "Acknowledgments"), entityBlock(8, "3. Results"),
		entityBlock(9, "1) Introduction"), entityBlock(10, "a) Details"), entityBlock(11, "(iv) Notes"),
		entityBlock(12, "(1) Cases, not the heading number"),
	}
	shadow, ok := headingShadowFromRecords(records, blocks, testChapterNumber)
	if !ok {
		t.Fatal("a stream with printed-0.1 is compared")
	}
	if shadow.Agree != 6 || shadow.Disagree != 1 || shadow.Unread != 2 || shadow.Unobserved != 1 {
		t.Errorf("counts %+v (%s)", shadow.Shadow, shadow.Message())
	}
}

func TestHeadingNumberReadsPrintedParenthesisFormsOnlyAtTheOpening(t *testing.T) {
	for _, test := range []struct {
		text string
		want string
	}{
		{"1) Introduction", "1)"},
		{"a) Details", "a)"},
		{"(iv) Notes", "(iv)"},
		{"(1) Cases, not the heading number", ""},
		{"(a) Letter in parentheses is not a heading number", ""},
		{"a) sentence-like heading text", "a)"},
		{"Sentence beginning with a) mid-sentence text", ""},
	} {
		if got := numberOnly(headingNumber.FindString(test.text)); got != test.want {
			t.Errorf("headingNumber.FindString(%q) = %q, want %q", test.text, got, test.want)
		}
	}
}

func TestPrintedHeadsSkipOpeningRules(t *testing.T) {
	rule := map[string]any{"type": "rule", "width_sp": int64(1), "height_sp": int64(1), "depth_sp": int64(0)}
	block := func(entity int64, text string) map[string]any {
		return map[string]any{"entity": entity, "content": []any{rule, map[string]any{"type": "text", "text": text}}}
	}
	caption, ok := captionShadowFromRecords(
		factStream("caption_head", map[string]any{"entity": int64(2), "printed": printedField("Figure 1")}),
		[]map[string]any{block(2, "Figure 1 Caption")}, paperdoc.CaptionHead)
	if !ok || caption.Agree != 1 || caption.Unread != 0 {
		t.Fatalf("caption shadow after a rule: ok %v, counts %+v", ok, caption)
	}
	heading, ok := headingShadowFromRecords(
		factStream("heading_number", map[string]any{"entity": int64(3), "printed": printedField("2")}),
		[]map[string]any{block(3, "2 Heading")}, testChapterNumber)
	if !ok || heading.Agree != 1 || heading.Unread != 0 {
		t.Fatalf("heading shadow after a rule: ok %v, counts %+v", ok, heading.Shadow)
	}
}

func TestLeadingTextReadsNumberAfterDrawnOrnament(t *testing.T) {
	block := testBlock(map[string]any{"content": []any{
		map[string]any{"type": "rule", "width_sp": int64(710000), "height_sp": int64(470000), "depth_sp": int64(0)},
		map[string]any{"type": "text", "text": "2.3 Heading"},
	}})
	if got := leadingText(block); got != "2.3 Heading" {
		t.Errorf("leadingText after drawn ornament = %q", got)
	}
}

func TestLeadingTextSkipsOnlyAnOpeningRule(t *testing.T) {
	text := func(value string) map[string]any { return map[string]any{"type": "text", "text": value} }
	rule := map[string]any{"type": "rule", "width_sp": int64(1), "height_sp": int64(1), "depth_sp": int64(0)}
	for _, test := range []struct {
		name  string
		spans []any
		want  string
	}{
		{"rule", []any{rule, text("1 Heading")}, "1 Heading"},
		{"rules", []any{rule, rule, text("Figure 1")}, "Figure 1"},
		{"text first", []any{text("Figure 1"), rule, text(" tail")}, "Figure 1"},
		{"rule with text first", []any{map[string]any{"type": "rule", "text": "[rule]", "width_sp": int64(1), "height_sp": int64(1), "depth_sp": int64(0)}, text("Figure 1")}, ""},
		{"rule without dimensions", []any{map[string]any{"type": "rule"}, text("Figure 1")}, ""},
		{"unpainted rule", []any{map[string]any{"type": "rule", "width_sp": int64(1), "height_sp": int64(0), "depth_sp": int64(0)}, text("Figure 1")}, ""},
		{"other first", []any{map[string]any{"type": "image"}, text("Figure 1")}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			block := testBlock(map[string]any{"content": test.spans})
			if got := leadingText(block); got != test.want {
				t.Errorf("leadingText = %q, want %q", got, test.want)
			}
		})
	}
}

// testChapterNumber stands for the book split's chapter expression: a number or letter, after a name or alone.
func testChapterNumber(text string) string {
	return testChapter.FindStringSubmatch(text)[1]
}

var testChapter = regexp.MustCompile(`\A(?:\p{L}+\s+)?(?:([0-9]+|[A-Z])\b)?`)

// A chapter or part prints its number after a name in its head ("Chapter 1", KOMA's "Part I."), or alone (the
// kernel's \thechapter); the chapter expression reads both sides. A section keeps the heading expression.
func TestShadowHeadingNumbersReadsChaptersWithTheChapterExpression(t *testing.T) {
	records := factStream("heading_number",
		map[string]any{"entity": int64(2), "printed": printedField("1")},
		map[string]any{"entity": int64(3), "printed": printedField("Part I.")},
		map[string]any{"entity": int64(4), "printed": printedField("Chapter 2")},
		map[string]any{"entity": int64(5), "printed": printedField("A")},
		map[string]any{"entity": int64(6), "printed": printedField("II")},
		map[string]any{"entity": int64(7), "printed": printedField("1.1")},
	)
	for _, entity := range []int64{2, 3, 4, 5, 6} {
		counter := "chapter"
		if entity == 3 || entity == 6 {
			counter = "part"
		}
		records = append(records, map[string]any{"kind": "heading", "type": "context", "entity": entity, "counter": counter})
	}
	records = append(records, map[string]any{"kind": "heading", "type": "context", "entity": int64(7), "counter": "section"})
	blocks := []map[string]any{
		entityBlock(2, "Chapter 1"), entityBlock(3, "Part I"), entityBlock(4, "2 Results"), entityBlock(5, "Appendix B"),
		entityBlock(6, "Part II"), entityBlock(7, "1.1 Setting"),
	}
	shadow, ok := headingShadowFromRecords(records, blocks, testChapterNumber)
	if !ok {
		t.Fatal("a stream with printed-0.1 is compared")
	}
	if shadow.Agree != 4 || shadow.Disagree != 1 || shadow.Unread != 1 {
		t.Errorf("counts %+v (%s)", shadow.Shadow, shadow.Message())
	}
}

func TestShadowPageNumbersComparesEachPageWithItsRecord(t *testing.T) {
	records := factStream("page_number",
		map[string]any{"entity": int64(1), "printed": printedField("i")},
		map[string]any{"entity": int64(2), "printed": printedField("1")},
		map[string]any{"entity": int64(3), "printed": printedField("2")},
		map[string]any{"entity": int64(4), "printed": printedField("3")},
		map[string]any{"entity": int64(5), "printed": map[string]any{"unobserved": "undecoded glyphs"}},
	)
	records = append(records,
		map[string]any{"kind": "page", "type": "number", "page": int64(1), "printed": "i"},
		map[string]any{"kind": "page", "type": "number", "page": int64(2), "printed": "1"},
		map[string]any{"kind": "page", "type": "number", "page": int64(3), "printed": `\textbf {2}`})
	shadow, ok := pageShadowFromRecords(records)
	if !ok {
		t.Fatal("a stream with printed-0.1 is compared")
	}
	if shadow.Agree != 2 || shadow.Disagree != 1 || shadow.Unread != 1 || shadow.Unobserved != 1 {
		t.Errorf("counts %+v (%s)", shadow.Shadow, shadow.Message())
	}
}

func TestShadowCaptionHeadsIgnoresStreamsWithoutTheExtension(t *testing.T) {
	records := []map[string]any{{"kind": "header", "protocol": "0.6", "adapter": "external"}}
	if _, ok := captionShadowFromRecords(records, nil, func(string) string { return "" }); ok {
		t.Error("a stream without printed-0.1 is not compared")
	}
}
