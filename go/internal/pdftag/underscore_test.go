package pdftag

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/glyphowner"
)

// ruleTagger is the page of papers6/0478 around one \_ in aer: TeX's owners hold the entry "_" of
// the rule at x 297.781, baseline 134.765 (the rule's left end and lower edge), owned by leaf p.
func ruleTagger(model string, entries ...[3]any) (*tagger, *prepared) {
	page := glyphowner.Page{Number: 1}
	for _, e := range entries {
		page.Text = append(page.Text, e[0].(string))
		page.X = append(page.X, e[1].(float64))
		page.Y = append(page.Y, e[2].(float64))
		page.Leaf = append(page.Leaf, 1)
	}
	builder := newBuilder(&document{})
	builder.leaves["p"] = &selem{role: "P", leaf: "p"}
	t := &tagger{builder: builder, leafText: map[string]expectedText{"p": {text: model}},
		owners: &glyphowner.Owners{Leaves: []string{"p"}, Pages: []glyphowner.Page{page}}}
	return t, &prepared{number: 1, mapper: &glyphMapper{frame: pageFrame{box: [4]float64{0, 0, 595.276, 841.89}}}}
}

var underscoreEntry = [3]any{"_", 297.78, 134.765}

func rulePage(t *testing.T, body string) []item {
	t.Helper()
	return interpretTest(t, "q 1 0 0 1 297.781 707.324 cm [] 0 d 0 J "+body+" Q")
}

func rulesTaken(t *testing.T, model, body string, entries ...[3]any) map[int]string {
	t.Helper()
	tagger, page := ruleTagger(model, entries...)
	page.items = rulePage(t, body)
	return tagger.pageRules(page)
}

// The rule TeX shipped as the owners' "_" entry is the model's underscore, stroked or filled.
func TestRuleOnTheOwnersUnderscoreEntryIsMarked(t *testing.T) {
	if got := rulesTaken(t, "1_0", "0.398 w 0 0 m 3.985 0 l S", underscoreEntry); len(got) != 1 {
		t.Fatalf("stroked rule: %v", got)
	}
	if got := rulesTaken(t, "1_0", "0 -0.199 3.985 0.398 re f", underscoreEntry); len(got) != 1 {
		t.Fatalf("filled rule: %v", got)
	}
}

// The rule reads back "_" from the written content.
func TestRuleIsWrittenWithTheDocumentsUnderscoreAndReadBack(t *testing.T) {
	items := interpretTest(t, "BT /F1 10 Tf 292.8316 100 Td (1) Tj ET q 1 0 0 1 297.781 707.324 cm 0.398 w 0 0 m 3.985 0 l S Q "+
		"BT /F1 10 Tf 301.766 100 Td (0) Tj ET")
	rule := -1
	for index, entry := range items {
		if entry.kind == kindPaint {
			rule = index
		}
	}
	tags := &pageTags{leafOf: func(int) string { return "p" }, objects: map[int]string{}, roleOf: func(string) string { return "P" },
		rules: map[int]string{rule: "p"}}
	content, marks := rewrite(items, tags)
	want := "/Span <</ActualText <FEFF005F>>> BDC\n0 0 m\n3.985 0 l\nS\nEMC\n"
	if !strings.Contains(string(content), want) || len(marks) != 3 {
		t.Fatalf("content %q, marks %v", content, marks)
	}
	operations, err := parseContent(content)
	if err != nil {
		t.Fatal(err)
	}
	written, err := newInterpreter(&pdfFile{objects: qpdfObjects{}}, interpretResources()).run(operations)
	if err != nil {
		t.Fatal(err)
	}
	glyphs := []paintedGlyph{{text: "1"}, {text: "0"}}
	read := pageTexts(written, glyphs, []int{0, 1})
	if got := read[0].plain + read[1].plain + read[2].plain; got != "1_0" {
		t.Fatalf("read %q", got)
	}
	plain, _ := rewrite(items, &pageTags{leafOf: tags.leafOf, objects: map[int]string{}, roleOf: tags.roleOf})
	operations, _ = parseContent(plain)
	unmarked, _ := newInterpreter(&pdfFile{objects: qpdfObjects{}}, interpretResources()).run(operations)
	read = pageTexts(unmarked, glyphs, []int{0, 1})
	if got := read[0].plain + read[1].plain; got != "10" {
		t.Fatalf("read %q without the rule's text", got)
	}
}

// A rule the owners have no "_" entry for, or one the model's text has no underscore for, stays a path.
func TestRuleWithoutTheOwnersEntryOrTheModelsUnderscoreStaysAPath(t *testing.T) {
	const body = "0.398 w 0 0 m 3.985 0 l S"
	for name, got := range map[string]map[int]string{
		"no entry":           rulesTaken(t, "1_0", body),
		"an entry elsewhere": rulesTaken(t, "1_0", body, [3]any{"_", 330.0, 134.765}),
		"an entry above":     rulesTaken(t, "1_0", body, [3]any{"_", 297.78, 120.0}),
		"another text":       rulesTaken(t, "1-0", body, [3]any{"-", 297.78, 134.765}),
		"model has none":     rulesTaken(t, "10", body, underscoreEntry),
	} {
		if len(got) != 0 {
			t.Errorf("%s: rules %v", name, got)
		}
	}
}

// An owners entry binds one path: the second rule on the same entry stays a path.
func TestOwnersUnderscoreEntryBindsOnePath(t *testing.T) {
	both := rulePage(t, "0.398 w 0 0 m 3.985 0 l S")
	tagger, page := ruleTagger("1_0_", underscoreEntry)
	page.items = append(both, both...)
	if got := tagger.pageRules(page); len(got) != 1 {
		t.Fatalf("two rules, one entry: %v", got)
	}
}

// A path that is no horizontal rule (slanted, bar-painted, vertical) is never bound, entry or not.
func TestPathsThatAreNoHorizontalRuleStayPaths(t *testing.T) {
	for name, body := range map[string]string{
		"slanted":            "0.398 w 0 0 m 3.985 1 l S",
		"stroked and filled": "0.398 w 0 0 m 3.985 0 l B",
		"vertical":           "0.398 w 0 0 m 0 3.985 l S",
	} {
		if got := rulesTaken(t, "1_0", body, underscoreEntry); len(got) != 0 {
			t.Errorf("%s: rules %v", name, got)
		}
	}
}
