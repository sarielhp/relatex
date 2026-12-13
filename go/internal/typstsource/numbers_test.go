package typstsource

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Tests of the Typst acceptance's number and count gaps (decision 154, item C-TY).

// A book's appendix chapter set as a paragraph ("Appendix A") above an unnumbered title
// leaves its first section, A.1, to start the lettered segment (books/0006, 0007): Typst then
// prints A.1, not 1.1.
func TestAppendixSectionStartsTheLetteredSegment(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := planHeadings([]headingEntry{
		{level: 1, printed: printed("1")},
		{level: 2, printed: printed("1.1")},
		{level: 1},
		{level: 2, printed: printed("A.1")},
		{level: 2, printed: printed("A.2")},
	})
	appendix := plan[3]
	if !appendix.hasSegment || appendix.numbering != `"A.1"` {
		t.Errorf("A.1 directive = %+v, want the segment's numbering \"A.1\"", appendix)
	}
	if plan[4].numbering != "" || plan[4].update != nil {
		t.Errorf("A.2 directive = %+v, want none", plan[4])
	}
	// REVTeX's subsection prints only its own letter (II, then A): no new segment.
	revtex := planHeadings([]headingEntry{{level: 1, printed: printed("II")}, {level: 2, printed: printed("A")}})
	if revtex[1].numbering != "" {
		t.Errorf("REVTeX subsection directive = %+v, want no numbering", revtex[1])
	}
}

// A run-in heading steps no counter (imsart's sections, papers5/1213): its directive sets
// the counter to its printed number, and a following element heading counts on from there.
func TestRuninHeadingsSetTheCounter(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := planHeadings([]headingEntry{
		{level: 1, printed: printed("1"), runin: true},
		{level: 2, printed: printed("1.1")},
		{level: 1, printed: printed("2"), runin: true},
		{level: 2, printed: printed("2.1"), runin: true},
	})
	want := []string{"1", "", "2", "2.1"}
	for index, directive := range plan {
		got := ""
		for _, value := range directive.update {
			if got != "" {
				got += "."
			}
			got += value.String()
		}
		if got != want[index] {
			t.Errorf("plan[%d].update = %q, want %q", index, got, want[index])
		}
	}
}

// A class that sets its sections below a title heading (llncs: level 2) switches to the lettered
// segment at its appendix section, A, and at the subsections of one deeper, C.1 (papers6/0261, 4/1090).
func TestAppendixBelowATitleLevelStartsTheLetteredSegment(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := planHeadings([]headingEntry{
		{level: 2, printed: printed("1")},
		{level: 3, printed: printed("1.1")},
		{level: 2, printed: printed("A")},
		{level: 3, printed: printed("A.1")},
	})
	if !plan[2].hasSegment || plan[2].segment != "upper" || plan[3].numbering != "" {
		t.Errorf("appendix A directive = %+v, A.1 = %+v, want the lettered segment from A", plan[2], plan[3])
	}
	deeper := planHeadings([]headingEntry{
		{level: 2, printed: printed("1")},
		{level: 3, printed: printed("1.1")},
		{level: 3, printed: printed("C.1")},
	})
	if !deeper[2].hasSegment || deeper[2].segment != "upper" {
		t.Errorf("C.1 directive = %+v, want the lettered segment", deeper[2])
	}
}

// A run-in heading at a level deeper than any heading before it (papers4/0877's level-4
// \paragraph{a.} under a section, with no subsection stepped yet): the plan must pad the
// counter state with zeros instead of slicing past it, and set the counter to the padded
// printed state.
func TestRuninDeepHeadingPadsTheCounterState(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := planHeadings([]headingEntry{
		{level: 1, printed: printed("1")},
		{level: 2, printed: printed("1.1")},
		{level: 4, printed: printed("a"), runin: true},
	})
	update := plan[2].update
	want := []string{"1", "1", "0", "1"}
	if len(update) != len(want) {
		t.Fatalf("update = %v, want %v", update, want)
	}
	for index, value := range update {
		if value.String() != want[index] {
			t.Errorf("update[%d] = %q, want %q", index, value.String(), want[index])
		}
	}
}

// An appendix whose top heading carries no printed number (papers4/1126: "Appendix D:" set
// unnumbered, its subsections "1."/"2.", their subsubsections "a."/"b."): the first heading
// whose own numeral kind leaves its level's recorded format starts the new segment, so
// Typst prints "a." there, not the main matter's "1.".
func TestAppendixShortFormsStartTheirSegment(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := planHeadings([]headingEntry{
		{level: 1, printed: printed("I")},
		{level: 2, printed: printed("A")},
		{level: 3, printed: printed("1")},
		{level: 1},
		{level: 2, printed: printed("1")},
		{level: 3, printed: printed("a")},
		{level: 3, printed: printed("b")},
	})
	// The switch lands on the first appendix subsection ("1." against the recorded
	// lettered "A."), and its numbering already covers the "a." subsubsections.
	start := plan[4]
	if !start.hasSegment {
		t.Fatalf("appendix subsection directive = %+v, want a segment switch", start)
	}
	if start.numbering == "" || !strings.Contains(start.numbering, `"a"`) || !strings.Contains(start.numbering, `"1"`) {
		t.Errorf("segment numbering = %q, want it to print 1 subsections and a subsubsections", start.numbering)
	}
	if plan[5].numbering != "" || plan[6].numbering != "" {
		t.Errorf("appendix subsubsection directives = %+v, %+v, want no switch", plan[5], plan[6])
	}
	// The main matter's own "1." subsection starts nothing.
	if plan[2].numbering != "" {
		t.Errorf("main subsection directive = %+v, want no switch", plan[2])
	}
}

// Figures numbered 1, 2 that become section-relative (A.1) at an appendix keep counting in Typst: the
// switch itself puts the counter right, the headings before it restart nothing (papers5/1246).
func TestSectionRelativeSwitchSetsTheCounter(t *testing.T) {
	section := "A"
	figures := newSeries("%s")
	figures.next("1")
	figures.next("2")
	figures.setSection(&section)
	directive := figures.next("A.1")
	if directive.mode == nil || directive.mode.kind != "sectioned" || directive.update == nil || directive.update.String() != "0" {
		t.Errorf("switch directive = %+v, want sectioned mode and counter update to 0", directive)
	}
}

// Two equations of one theorem whose numbering changes between them (papers6/1404: (i) read as the
// ninth letter, then (ii)): their numbering #sets are hoisted out of the theorem and collapse into
// the last, so each carries the number it printed.
func TestEquationsInAHoistedBlockCarryTheirOwnNumbering(t *testing.T) {
	e := &exporter{equations: newSeries("(%s)"), labelNumbers: map[string]string{}, placed: map[string]string{},
		labels: map[string]string{}, scopeDepth: 1}
	first, second := "(i)", "(ii)"
	if got := e.equation("x", &first, ""); !strings.Contains(got, `numbering: _ => "(i)"`) {
		t.Errorf("first equation = %q", got)
	}
	if got := e.equation("y", &second, ""); !strings.Contains(got, `numbering: _ => "(ii)"`) {
		t.Errorf("second equation = %q", got)
	}
}

// A footnote is set with the document's first styles, before the equation numbering's #set:
// a numbered display in it carries its own numbering, so it prints and counts where LaTeX
// counted it (papers2/0442 numbered two lower from (47) on).
func TestEquationInAFootnoteCarriesItsNumbering(t *testing.T) {
	e := &exporter{equations: newSeries("(%s)"), labelNumbers: map[string]string{}, placed: map[string]string{},
		labels: map[string]string{}}
	tag := "(1)"
	if got := e.equation("x", &tag, ""); got != "#set math.equation(numbering: \"(1)\")\n$ x $" {
		t.Errorf("body equation = %q", got)
	}
	e.noteDepth = 1
	tag = "(2)"
	if got := e.equation("y", &tag, ""); got != `#math.equation(block: true, numbering: _ => "(2)", $y$)` {
		t.Errorf("footnote equation = %q", got)
	}
}

// A section printed 0 (\setcounter{section}{-1}) cannot be a negative Typst counter update: the
// heading carries the number itself and the counter is set to it, so the next section is 1.
func TestSectionPrintedZeroIsNotANegativeUpdate(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := planHeadings([]headingEntry{
		{level: 1, printed: printed("0")},
		{level: 1, printed: printed("1")},
	})
	if plan[0].update != nil || len(plan[0].shifted) != 1 || plan[0].shifted[0].String() != "0" {
		t.Errorf("section 0 directive = %+v, want shifted [0] and no update", plan[0])
	}
	if plan[1].update != nil || plan[1].shifted != nil {
		t.Errorf("section 1 directive = %+v, want none", plan[1])
	}
}

// A display numbered by a function prints its whole tag in a reference: "(15a)" is the
// reference: "(" @ref ")", the preamble leaves the numbering's own parentheses off the reference (papers2/0245 printed ((15a))).
func TestReferenceToAnOverriddenTagKeepsOneParenthesis(t *testing.T) {
	e := &exporter{equations: newSeries("(%s)"), labelNumbers: map[string]string{}, placed: map[string]string{},
		labels: map[string]string{"eq:a": "eq:a"}, document: &paperdoc.Document{Labels: map[string]*paperdoc.Label{"eq:a": {Number: new("15a")}}}}
	tag := "(15a)"
	e.equation("x", &tag, "eq:a")
	e.placedBefore = e.placed
	got := e.reference(&paperdoc.Span{Type: "reference", Text: new("(15a)"), Label: new("eq:a")})
	if want := "(" + refMark("eq:a") + ")"; got != want {
		t.Errorf("reference = %q, want %q", got, want)
	}
}

// A Beamer title's \footnote (slides/0005) is written once, in the title, not again among the
// notes no text calls.
func TestTitleNoteIsWrittenOnce(t *testing.T) {
	note := map[string]any{"id": "n1", "type": "note", "children": []any{"np"}, "number": "1", "callsites": []any{"t"}}
	noteText := map[string]any{"id": "np", "type": "paragraph", "content": []any{text("Based on a book.")}}
	title := map[string]any{"id": "t", "type": "paragraph", "children": []any{}, "content": []any{text("Finance"),
		map[string]any{"type": "note_reference", "target": "n1"}}}
	document := testDocument(nil, []map[string]any{note, noteText}, nil)
	nodes := document["nodes"].(map[string]any)
	root := nodes["root"].(map[string]any)
	root["children"] = []any{"t", "section"}
	nodes["t"] = title
	document["frontmatter"] = map[string]any{"title": "Finance"}
	document["note_order"] = []any{"n1"}
	output, _ := renderTest(t, document)
	if count := strings.Count(output, "Based on a book."); count != 1 {
		t.Errorf("the note is written %d times:\n%s", count, output)
	}
}

// A caption whose head is set in bold with no separator ("Fig. 9 Comparisons", papers3/0837)
// is a figure; an algorithm float among the figures names its own supplement.
func TestBareCaptionHeadMakesAFigure(t *testing.T) {
	float := func(id, caption, head, rest string) []map[string]any {
		return []map[string]any{
			{"id": id, "type": "figure_float", "children": []any{caption}},
			{"id": caption, "type": "float_caption", "children": []any{caption + "-text"}},
			{"id": caption + "-text", "type": "paragraph", "content": []any{boldText(head), text(rest)}},
		}
	}
	first, second := float("f1", "c1", "Fig. 1", " A picture."), float("f2", "c2", "Algorithm 1", " Steps.")
	// An empty \caption{} leaves the head alone, in the class's plain font (papers4/1108).
	third := float("f3", "c3", "Fig. 2", "")
	third[2]["content"] = []any{text("Fig. 2")}
	extra := slices.Concat(first[1:], second[1:], third[1:])
	document := testDocument([]map[string]any{first[0], second[0], third[0]}, extra, nil)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "caption: [],\n  kind: image,") {
		t.Errorf("empty caption:\n%s", output)
	}
	if !strings.Contains(output, "caption: [A picture.],\n  kind: image,") {
		t.Errorf("figure:\n%s", output)
	}
	if !strings.Contains(output, "caption: [Steps.],\n  kind: image, supplement: [Algorithm],") {
		t.Errorf("algorithm:\n%s", output)
	}
	if !strings.Contains(output, "set figure(supplement: [Fig.])") {
		t.Errorf("supplement:\n%s", output)
	}
}

// An uncaptioned float emits an unnumbered #figure so counts see it while numbered figures
// before and after keep LaTeX's numbers (books/0007).
func TestUncaptionedFloatDoesNotShiftNumberedFigures(t *testing.T) {
	captioned := func(id, caption, head string) []map[string]any {
		return []map[string]any{
			{"id": id, "type": "figure_float", "children": []any{id + "-body", caption}},
			{"id": id + "-body", "type": "paragraph", "content": []any{text(id + " body")}},
			{"id": caption, "type": "float_caption", "children": []any{caption + "-text"}},
			{"id": caption + "-text", "type": "paragraph", "content": []any{text(head)}},
		}
	}
	first := captioned("f1", "c1", "Figure 1: First.")
	second := captioned("f2", "c2", "Figure 2: Second.")
	bareFig := []map[string]any{
		{"id": "fb", "type": "figure_float", "children": []any{"fb-body"}},
		{"id": "fb-body", "type": "paragraph", "content": []any{text("Uncaptioned figure")}},
	}
	bareTab := []map[string]any{
		{"id": "tb", "type": "table_float", "children": []any{"tb-body"}},
		{"id": "tb-body", "type": "paragraph", "content": []any{text("Uncaptioned table")}},
	}
	extra := slices.Concat(first[1:], bareFig[1:], bareTab[1:], second[1:])
	document := testDocument([]map[string]any{first[0], bareFig[0], bareTab[0], second[0]}, extra, nil)
	output, _ := renderTest(t, document)
	for _, want := range []string{
		"#figure(\n  [Uncaptioned figure],\n  kind: image, numbering: none,\n)",
		"#figure(\n  [Uncaptioned table],\n  kind: table, numbering: none,\n)",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%s", want, output)
		}
	}
	if strings.Contains(output, ".update(") {
		t.Errorf("unexpected counter update after uncaptioned float:\n%s", output)
	}
	typstBin, typstErr := exec.LookPath("typst")
	if typstErr != nil {
		t.Skip("typst not installed")
	}
	workDir := t.TempDir()
	mainPath := filepath.Join(workDir, "main.typ")
	if writeErr := os.WriteFile(mainPath, []byte(output), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	writeSupportTest(t, workDir)
	queried, queryErr := exec.Command(typstBin, "eval", "--ignore-system-fonts", "--format", "json", "--in", mainPath,
		`query(figure).map(f => if f.numbering != none { counter(figure.where(kind: f.kind)).at(f.location()) } else { none })`).CombinedOutput()
	if queryErr != nil {
		t.Fatalf("typst eval failed: %v\n%s\n%s", queryErr, queried, output)
	}
	if got := strings.TrimSpace(string(queried)); got != "[[1],null,null,[2]]" {
		t.Errorf("figure numbers = %s, want [[1],null,null,[2]]", got)
	}
}

// A custom tag prints exactly as recorded: "(P)" and "(4NLS)" keep their parentheses as an
// override and step no counter, so the next ordinary number counts on (papers5/1346, papers6/0836).
func TestCustomTagPrintsExactlyAndStepsNoCounter(t *testing.T) {
	series := newSeries("(%s)")
	for _, tag := range []string{"(P)", "(4NLS)"} {
		directive := series.next(tag)
		if directive.override == nil || *directive.override != tag || directive.mode != nil {
			t.Errorf("%s directive = %+v, want override %q only", tag, directive, tag)
		}
	}
	if got := series.next("(1)"); got.override != nil {
		t.Errorf("(1) after custom tags = %+v, want the counter's first number", got)
	}
	// A bare tag (a \tag* symbol) prints bare, likewise as an override.
	bare := series.next("†")
	if bare.override == nil || *bare.override != "†" {
		t.Errorf("bare tag directive = %+v, want override \"†\"", bare)
	}
	if got := series.next("(2)"); got.override != nil {
		t.Errorf("(2) = %+v, want a pattern number", got)
	}
}

// A display's tag text: parenthesised as recorded, or bare only when a math span carries it
// (\tag*{$\dagger$}); a lone word or digit in prose is no tag.
func TestTagTextShapes(t *testing.T) {
	for text, want := range map[string]bool{
		"(P)": true, "(4NLS)": true, "(12a)": true,
		"†": true, "‡‡": true, "4NLS": true,
		"and": false, "12": false, "": false, "x + y": false, "(x": false,
	} {
		if got := isTagText(text); got != want {
			t.Errorf("isTagText(%q) = %v, want %v", text, got, want)
		}
	}
}

// A math row's recorded tag prints as recorded: bare □ stays bare, "(9a)" keeps its parentheses.
func TestRowTagPrintsAsRecorded(t *testing.T) {
	if got := rowTag(&paperdoc.Node{Tag: new("□")}); got != "□" {
		t.Errorf("bare row tag = %q, want \"□\"", got)
	}
	if got := rowTag(&paperdoc.Node{Tag: new("(9a)")}); got != "(9a)" {
		t.Errorf("parenthesised row tag = %q, want \"(9a)\"", got)
	}
}
