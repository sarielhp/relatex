package typstsource

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// layoutWordsAt: layout words for names, each word's box centred at centre on the line y
// (the word's text, its width at 6pt a character): the recorded page-1 boxes a test hands
// the exporter, as rounds of (name, centre, y).
func layoutWordsAt(names []string, centres []float64, ys []float64) []pagesetup.LayoutWord {
	words := []pagesetup.LayoutWord{}
	for index, name := range names {
		x := centres[index]
		for _, token := range strings.Fields(name) {
			width := float64(len([]rune(token))) * 6
			words = append(words, pagesetup.LayoutWord{Text: token, Boxes: [][]float64{{x - width/2, ys[index], x + width/2, ys[index] + 9}}})
			x += width + 3
		}
	}
	return words
}

// renderWithWords: renderTest with page-1 layout words handed to the exporter.
func renderWithWords(t *testing.T, document map[string]any, words []pagesetup.LayoutWord) string {
	t.Helper()
	doc := paperdoc.FromMap(document)
	e := hosted(core.DocFacts{Document: doc, Nodes: doc.Nodes, Directory: t.TempDir(), Root: testRoot,
		FirstWords: words}, &testWriter{})
	indexDocument(e.ctx)
	output, _ := render(e.ctx), e.ctx.Labels.Placements()
	return output
}

// renderWithPage: renderTest with the page geometry and text size handed to the exporter.
func renderWithPage(t *testing.T, document map[string]any, page pagesetup.PageSetup, words ...pagesetup.LayoutWord) string {
	t.Helper()
	doc := paperdoc.FromMap(document)
	e := hosted(core.DocFacts{Document: doc, Nodes: doc.Nodes, Directory: t.TempDir(), Root: testRoot, FirstWords: words}, &testWriter{})
	e.ctx.Page = page
	indexDocument(e.ctx)
	return render(e.ctx)
}

// acmartGridDocument: six authors in three printed columns (papers4/0958's shape): four
// share one affiliation, the rest each their own; the author blocks print every name first
// and the affiliation lines after (the shared-list shape), each on its own line as the model
// set them, so no author's lines follow only their own name.
func acmartGridDocument() map[string]any {
	names := []string{"Mengze Hong", "Di Jiang", "Chen Jason Zhang", "Zichang Guo", "Yawen Li", "Jun Chen"}
	affiliations := []string{
		"Hong Kong Polytechnic University Hong Kong, China",
		"Hong Kong Polytechnic University Hong Kong, China",
		"Hong Kong Polytechnic University Hong Kong, China",
		"Hong Kong Polytechnic University Hong Kong, China",
		"Beijing University of Posts and Telecommunications Beijing, China",
		"Independent Researcher Hong Kong, China",
	}
	authors := []any{}
	blocks := []map[string]any{paragraphOf("title", "A Study")}
	for index, name := range names {
		authors = append(authors, map[string]any{"name": name, "affiliations": []any{affiliations[index]}, "emails": []any{}})
		blocks = append(blocks, paragraphOf("auth"+name, name))
	}
	seen := map[string]bool{}
	for _, affiliation := range affiliations {
		if seen[affiliation] {
			continue
		}
		seen[affiliation] = true
		parts := strings.Split(affiliation, " Hong Kong, China")
		blocks = append(blocks, paragraphOf("aff"+affiliation, parts[0]))
		if len(parts) > 1 {
			blocks = append(blocks, paragraphOf("city"+affiliation, "Hong Kong, China"))
		}
	}
	front := map[string]any{"title": "A Study", "authors": authors}
	return frontDocument(blocks, nil, front)
}

// The layout sets the authors in three columns (names stacked in each): the writer prints
// the cells side by side, the shared affiliation once per cell, never the run-on list.
func TestGroupedAuthorGridFromLayout(t *testing.T) {
	names := []string{"Mengze Hong", "Di Jiang", "Chen Jason Zhang", "Zichang Guo", "Yawen Li", "Jun Chen"}
	centres := []float64{130, 130, 260, 260, 470, 130}
	ys := []float64{100, 114, 100, 114, 100, 150}
	words := layoutWordsAt(names, centres, ys)
	output := renderWithWords(t, acmartGridDocument(), words)
	if !strings.Contains(output, "#align(center)[#grid(columns: 3, ") || !strings.Contains(output, "#align(center)[#grid(columns: 1, ") {
		t.Errorf("layout columns must print a three-column author grid:\n%s", output)
	}
	if strings.Count(output, "Hong Kong Polytechnic University") != 2 {
		t.Errorf("the shared affiliation prints once per cell that carries it:\n%s", output)
	}
	for _, name := range names {
		if strings.Count(output, name) != 1 {
			t.Errorf("author %q must print once, in the grid:\n%s", name, output)
		}
	}
	if strings.Contains(output, "Mengze Hong, Di Jiang") {
		t.Errorf("the run-on name list must not print:\n%s", output)
	}
}

// Names flowing in one centred paragraph (llncs): the layout words' gaps are spaces, so no
// grid prints and the shared list stands as before.
func TestFlowingAuthorNamesKeepSharedList(t *testing.T) {
	names := []string{"Mengze Hong", "Di Jiang", "Chen Jason Zhang"}
	centres := []float64{200, 275, 340}
	ys := []float64{100, 100, 100}
	words := layoutWordsAt(names, centres, ys)
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Mengze Hong, Di Jiang, Chen Jason Zhang"),
		paragraphOf("aff", "Hong Kong Polytechnic University")}, nil,
		map[string]any{"title": "A Study", "authors": []any{
			map[string]any{"name": "Mengze Hong", "affiliations": []any{"Hong Kong Polytechnic University"}, "emails": []any{}},
			map[string]any{"name": "Di Jiang", "affiliations": []any{"Hong Kong Polytechnic University"}, "emails": []any{}},
			map[string]any{"name": "Chen Jason Zhang", "affiliations": []any{"Hong Kong Polytechnic University"}, "emails": []any{}},
		}})
	output := renderWithWords(t, document, words)
	if strings.Contains(output, "#grid(") {
		t.Errorf("flowing names must not print a grid:\n%s", output)
	}
	if !strings.Contains(output, "Mengze Hong, Di Jiang, Chen Jason Zhang") {
		t.Errorf("the shared name list must stand:\n%s", output)
	}
}

// The page-1 acmart licence block (papers4/0958, papers/0007): the recorded decorations
// print at the foot of the first column, at their recorded size, once each.
func TestCopyrightLicencePrintsAtColumnFoot(t *testing.T) {
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Ada Lovelace, Alan Turing"),
		paragraphOf("aff", "Engine Lab")}, nil,
		map[string]any{"title": "A Study", "authors": []any{
			map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
			map[string]any{"name": "Alan Turing", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
		}})
	size := int64(458752) // 7pt
	rows := []frontpage.Decoration{
		{Page: 1, Source: "acmart-copyright", HasRuns: true, Text: "This work is licensed under a Creative Commons Attribution 4.0 International License.",
			Runs: []frontpage.DecorationRun{{Text: "This work is licensed under a Creative Commons Attribution 4.0 International License.", Style: &stylemodel.Style{SizeSP: size}, HasStyle: true}}},
		{Page: 1, Source: "acmart-copyright", HasRuns: true, Text: "© 2026 Copyright held by the owner/author(s). ACM ISBN 979-8-4007-2308-7/2026/04",
			Runs: []frontpage.DecorationRun{{Text: "© 2026 Copyright held by the owner/author(s). ACM ISBN 979-8-4007-2308-7/2026/04", Style: &stylemodel.Style{SizeSP: size}, HasStyle: true}}},
		{Page: 2, Source: "acmart-copyright", Text: "A later page licence that must not print"},
		{Page: 1, Source: "latex-outputpage", Text: "Running head that must not print"},
	}
	document["page_decorations"] = frontpage.EncodeDecorations(rows)
	output, _ := renderTest(t, document)
	for _, want := range []string{
		`#place(bottom, float: true)[#block[#set text(size: 7pt)`,
		"This work is licensed under a Creative Commons Attribution 4.0 International License.",
		"ACM ISBN 979-8-4007-2308-7/2026/04",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q in:\n%s", want, output)
		}
	}
	if strings.Contains(output, "later page licence") || strings.Contains(output, "Running head that must not print") {
		t.Errorf("only page 1's licence block prints:\n%s", output)
	}
	if strings.Count(output, "licensed under a Creative Commons") != 1 {
		t.Errorf("the licence prints once:\n%s", output)
	}
}

// flowLineWords: one flowing printed line: the text's tokens laid left to right from x
// at y, a space (3pt) between neighbours. Returns the words and the x past the last.
func flowLineWords(text string, x, y float64) ([]pagesetup.LayoutWord, float64) {
	words := []pagesetup.LayoutWord{}
	for _, token := range strings.Fields(text) {
		width := float64(len([]rune(token))) * 6
		words = append(words, pagesetup.LayoutWord{Text: token, Boxes: [][]float64{{x, y, x + width, y + 9}}})
		x += width + 3
	}
	return words, x - 3
}

var layoutRowNames = []string{"Ada Lovelace", "Alan Turing", "Grace Hopper", "Edsger Dijkstra", "Barbara Liskov", "Donald Knuth"}
var layoutRowAffils = []string{"Lab Alpha", "Lab Bravo", "Lab Charlie", "Lab Delta", "Lab Echo", "Lab Foxtrot"}

// Per-author blocks the layout sets in rows 3+2+1 (papers/0169, the IEEEtran case): the
// writer prints each of those rows as a grid of its own in the middle of the page,
// every author once and in order.
func TestPerAuthorLayoutRowsPrintAsCentredGrid(t *testing.T) {
	names := layoutRowNames
	centres := []float64{120, 300, 480, 210, 390, 300}
	ys := []float64{100, 100, 100, 160, 160, 220}
	words := layoutWordsAt(names, centres, ys)
	document := perAuthorFixture(names, layoutRowAffils, []string{"", "", "", "", "", ""})
	output := renderWithWords(t, document, words)
	if !strings.Contains(output, "#align(center)[#grid(columns: 3, column-gutter: 1.5em, [#align(center)[") {
		t.Errorf("layout rows 3+2+1 must open with a row of three:\n%s", output)
	}
	for _, want := range []string{"#align(center)[#grid(columns: 2, column-gutter: 1.5em, [#align(center)[Edsger Dijkstra", "#align(center)[#grid(columns: 1, column-gutter: 1.5em, [#align(center)[Donald Knuth"} {
		if !strings.Contains(output, want) {
			t.Errorf("short rows must stand in the middle, want %q in:\n%s", want, output)
		}
	}
	at := -1
	for _, name := range names {
		index := strings.Index(output, name)
		if index < 0 || index < at || strings.Count(output, name) != 1 {
			t.Errorf("author %q must print once, in author order:\n%s", name, output)
		}
		at = index
	}
}

// Per-author blocks the layout stacks on successive lines (revtex): the blocks stack
// full-width in order, no grid.
func TestPerAuthorLayoutStackedRowsPrintStacked(t *testing.T) {
	names := layoutRowNames[:3]
	words := layoutWordsAt(names, []float64{200, 200, 200}, []float64{100, 140, 180})
	document := perAuthorFixture(names, layoutRowAffils[:3], []string{"", "", ""})
	output := renderWithWords(t, document, words)
	if strings.Contains(output, "#grid(") {
		t.Errorf("stacked layout rows must not print a grid:\n%s", output)
	}
	for _, want := range []string{"#align(center)[Ada Lovelace \\ Lab Alpha", "#align(center)[Alan Turing \\ Lab Bravo", "#align(center)[Grace Hopper \\ Lab Charlie"} {
		if strings.Count(output, want) != 1 {
			t.Errorf("each stacked block must print once, want %q in:\n%s", want, output)
		}
	}
}

// Per-author source blocks whose names the layout sets as one flowing paragraph
// (papers2/0388): the shared list stands (names joined, affiliations once after),
// not per-author cells.
func TestFlowingPerAuthorLayoutKeepsSharedList(t *testing.T) {
	names := layoutRowNames[:4]
	words, _ := flowLineWords(strings.Join(names, " "), 100, 100)
	document := perAuthorFixture(names, layoutRowAffils[:4], []string{"", "", "", ""})
	output := renderWithWords(t, document, words)
	if strings.Contains(output, "#grid(") {
		t.Errorf("flowing names must not print a grid:\n%s", output)
	}
	if !strings.Contains(output, "#align(center)[Ada Lovelace, Alan Turing, Grace Hopper, Edsger Dijkstra]") {
		t.Errorf("the shared name list must stand:\n%s", output)
	}
	for _, affil := range layoutRowAffils[:4] {
		if strings.Count(output, affil) != 1 {
			t.Errorf("affiliation %q must print once in the shared lines:\n%s", affil, output)
		}
	}
}

// A mix on a line — one pair joined by running text, the next set apart in its own
// cell — is neither a flowing paragraph nor rows of cells: today's per-author grid
// heuristic stands (a flowing grid of as many columns as fit, no padding).
func TestMixedLayoutPerAuthorKeepsHeuristicGrid(t *testing.T) {
	names := layoutRowNames[:4]
	first, end := flowLineWords("Ada Lovelace Alan Turing", 100, 100)
	third, _ := flowLineWords("Grace Hopper", end+63, 100)
	fourth, _ := flowLineWords("Edsger Dijkstra", 100, 160)
	words := append(append(first, third...), fourth...)
	document := perAuthorFixture(names, layoutRowAffils[:4], []string{"ada@x.org", "alan@x.org", "grace@x.org", "edsger@x.org"})
	output := renderWithWords(t, document, words)
	if !strings.Contains(output, "#grid(columns: (1fr, 1fr, 1fr, 1fr), column-gutter: 0.5em, row-gutter: 1em, ") {
		t.Errorf("a mixed layout must keep the heuristic grid:\n%s", output)
	}
	if strings.Contains(output, "[]") {
		t.Errorf("the heuristic flowing grid must not pad cells:\n%s", output)
	}
	at := -1
	for _, name := range names {
		index := strings.Index(output, name)
		if index < 0 || index < at {
			t.Errorf("author %q must print in author order:\n%s", name, output)
		}
		at = index
	}
}

// Grouped cells whose leaders stand in printed rows 3+1 (papers4/0958's shape with a
// short last row): the cells print in those rows, the short row in the middle.
func TestGroupedAuthorGridLeaderRowsCentreShortRow(t *testing.T) {
	names := []string{"Mengze Hong", "Di Jiang", "Chen Jason Zhang", "Zichang Guo", "Yawen Li", "Jun Chen"}
	centres := []float64{130, 130, 260, 260, 470, 130}
	ys := []float64{100, 114, 100, 114, 100, 150}
	words := layoutWordsAt(names, centres, ys)
	output := renderWithWords(t, acmartGridDocument(), words)
	if !strings.Contains(output, "#align(center)[#grid(columns: 1, column-gutter: 1.5em, [#align(center)[Jun Chen") {
		t.Errorf("the short leader row must stand in the middle:\n%s", output)
	}
	at := -1
	for _, lead := range []string{"Mengze Hong", "Chen Jason Zhang", "Yawen Li", "Jun Chen"} {
		index := strings.Index(output, lead)
		if index < 0 || index < at {
			t.Errorf("cell leader %q must print in row order:\n%s", lead, output)
		}
		at = index
	}
}

// A wrapping name paragraph whose mark words sit low on the first line
// (papers2/0388: tight comma boxes below the line's centre) is one flowing
// paragraph, not line groups: the shared list stands.
func TestWrappingNameParagraphWithLowMarksKeepsSharedList(t *testing.T) {
	names := layoutRowNames[:4]
	line1, _ := flowLineWords("Ada Lovelace Alan Turing", 100, 100)
	comma := pagesetup.LayoutWord{Text: ",", Boxes: [][]float64{{300, 105, 303, 109}}}
	line2, _ := flowLineWords("Grace Hopper Edsger Dijkstra", 100, 120)
	words := append(append(line1, comma), line2...)
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Ada Lovelace, Alan Turing, Grace Hopper, Edsger Dijkstra"),
		paragraphOf("aff1", "Engine Lab, London"),
		paragraphOf("aff2", "College, Cambridge")}, nil,
		map[string]any{"title": "A Study", "authors": []any{
			map[string]any{"name": names[0], "affiliations": []any{"Engine Lab, London"}, "emails": []any{}},
			map[string]any{"name": names[1], "affiliations": []any{"Engine Lab, London"}, "emails": []any{}},
			map[string]any{"name": names[2], "affiliations": []any{"College, Cambridge"}, "emails": []any{}},
			map[string]any{"name": names[3], "affiliations": []any{"College, Cambridge"}, "emails": []any{}},
		}})
	output := renderWithWords(t, document, words)
	if !strings.Contains(output, "#align(center)[Ada Lovelace, Alan Turing, Grace Hopper, Edsger Dijkstra]") {
		t.Errorf("a wrapping name paragraph must keep the shared list:\n%s", output)
	}
	if strings.Contains(output, "Alan Turing \\ Engine Lab") {
		t.Errorf("mark words on a name line must not split line groups:\n%s", output)
	}
}

// Elsarticle line groups (papers6/1119: one affiliation's authors on a flowing line,
// their affiliation lines, then the next affiliation's authors): each printed group
// prints its names joined, its affiliation lines once, in one centred block.
func TestLayoutLineGroupsPrintPerAffiliation(t *testing.T) {
	names := layoutRowNames[:4]
	line1, end := flowLineWords("Ada Lovelace Alan Turing", 100, 100)
	between, _ := flowLineWords("Engine Lab, London", 100, 120)
	line2, _ := flowLineWords("Grace Hopper Edsger Dijkstra", 100, 140)
	_ = end
	words := append(append(line1, between...), line2...)
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Ada Lovelace, Alan Turing, Grace Hopper, Edsger Dijkstra"),
		paragraphOf("aff1", "Engine Lab, London"),
		paragraphOf("aff2", "College, Cambridge")}, nil,
		map[string]any{"title": "A Study", "authors": []any{
			map[string]any{"name": names[0], "affiliations": []any{"Engine Lab, London"}, "emails": []any{}},
			map[string]any{"name": names[1], "affiliations": []any{"Engine Lab, London"}, "emails": []any{}},
			map[string]any{"name": names[2], "affiliations": []any{"College, Cambridge"}, "emails": []any{}},
			map[string]any{"name": names[3], "affiliations": []any{"College, Cambridge"}, "emails": []any{}},
		}})
	output := renderWithWords(t, document, words)
	want := "#align(center)[Ada Lovelace, Alan Turing \\ Engine Lab, London \\ Grace Hopper, Edsger Dijkstra \\ College, Cambridge]"
	if !strings.Contains(output, want) {
		t.Errorf("line groups must print names, then each group's affiliations once:\nwant %q in:\n%s", want, output)
	}
	if strings.Contains(output, "#grid(") {
		t.Errorf("line groups must not print a grid:\n%s", output)
	}
}

// Pure name lines printed by the layout (papers5/1245: the author block line by line,
// no affiliation lines in the author blocks): each recorded line prints as its own line,
// at the recorded line pitch, with raised marks that do not inflate the line.
func TestLayoutPureNameLinesPrintAsRecordedLines(t *testing.T) {
	names := []string{"Alice", "Bob", "Carol", "Dave"}
	line1, _ := flowLineWords("Alice Bob", 100, 100)
	line2, _ := flowLineWords("Carol Dave", 100, 120)
	words := append(line1, line2...)
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Alice"), mathSpan("m1"), text(", Bob"), mathSpan("m2"), text(", Carol"), mathSpan("m3"), text(", Dave"), mathSpan("m4"),
	}}
	authors := []any{}
	for _, name := range names {
		authors = append(authors, map[string]any{"name": name, "affiliations": []any{}, "emails": []any{}})
	}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine}, []map[string]any{
		markNode("m1", "1"), markNode("m2", "1"), markNode("m3", "1"), markNode("m4", "1"),
	}, map[string]any{"title": "A Study", "authors": authors})
	output := renderWithWords(t, document, words)
	mark := "#box(height: 0pt, clip: false)[$\"\"^(1)$]"
	want := "#align(center)[#set par(leading: 12.76pt); Alice" + mark + ", Bob" + mark + " \\ Carol" + mark + ", Dave" + mark + "]"
	if !strings.Contains(output, want) {
		t.Errorf("pure name lines must print each recorded line separately:\nwant %q in:\n%s", want, output)
	}
}

// Names on one recorded printed line stay one flowing line.
func TestLayoutSingleNameLineStaysOneLine(t *testing.T) {
	names := []string{"Alice Smith", "Bob Jones", "Carol White"}
	words, _ := flowLineWords(strings.Join(names, " "), 100, 100)
	authors := []any{}
	for _, name := range names {
		authors = append(authors, map[string]any{"name": name, "affiliations": []any{}, "emails": []any{}})
	}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Alice Smith, Bob Jones, Carol White")}, nil,
		map[string]any{"title": "A Study", "authors": authors})
	output := renderWithWords(t, document, words)
	if !strings.Contains(output, "#align(center)[Alice Smith, Bob Jones, Carol White]") {
		t.Errorf("one recorded name line must stay one flowing line:\n%s", output)
	}
	if strings.Contains(output, ` \ `) {
		t.Errorf("one recorded name line must not split:\n%s", output)
	}
}

// An author whose name wraps across the printed line break stays whole in the line where
// the name ends; the wrapped name's whole-name box reaches back to the next line's margin
// and must not reorder the line it starts on.
func TestLayoutWrappedAuthorNameKeepsOrderAndLineGroups(t *testing.T) {
	names := []string{"Ada Lovelace", "Alan Turing", "Grace Hopper"}
	line1, _ := flowLineWords("Ada Lovelace Alan", 100, 100)
	line2, _ := flowLineWords("Turing Grace Hopper", 50, 120)
	words := append(line1, line2...)
	authors := []any{}
	for _, name := range names {
		authors = append(authors, map[string]any{"name": name, "affiliations": []any{}, "emails": []any{}})
	}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Ada Lovelace, Alan Turing, Grace Hopper")}, nil,
		map[string]any{"title": "A Study", "authors": authors})
	output := renderWithWords(t, document, words)
	want := "#align(center)[#set par(leading: 12.76pt); Ada Lovelace \\ Alan Turing, Grace Hopper]"
	if !strings.Contains(output, want) {
		t.Errorf("wrapped author names must keep order and line groups:\nwant %q in:\n%s", want, output)
	}
}

// One recorded author per printed line, several lines: each recorded line prints as its own
// line at the recorded pitch.
func TestLayoutOneAuthorPerLinePrintsEachLine(t *testing.T) {
	names := []string{"Alice", "Bob", "Carol"}
	words := []pagesetup.LayoutWord{}
	for index, name := range names {
		line, _ := flowLineWords(name, 100, 100+float64(index)*20)
		words = append(words, line...)
	}
	authors := []any{}
	for _, name := range names {
		authors = append(authors, map[string]any{"name": name, "affiliations": []any{}, "emails": []any{}})
	}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Alice, Bob, Carol")}, nil,
		map[string]any{"title": "A Study", "authors": authors})
	output := renderWithWords(t, document, words)
	want := "#align(center)[#set par(leading: 12.76pt); Alice \\ Bob \\ Carol]"
	if !strings.Contains(output, want) {
		t.Errorf("one author per recorded line must print each line separately:\nwant %q in:\n%s", want, output)
	}
}

// A grid layout whose recorded lines each hold one name (so the flowing-name test is
// vacuously true) still prints the three-column grid, not line groups.
func TestGroupedAuthorGridWinsWithOneNamePerLine(t *testing.T) {
	names := []string{"Mengze Hong", "Di Jiang", "Chen Jason Zhang", "Zichang Guo", "Yawen Li", "Jun Chen"}
	centres := []float64{130, 260, 470, 130, 260, 470}
	ys := []float64{100, 114, 128, 142, 156, 170}
	words := layoutWordsAt(names, centres, ys)
	output := renderWithWords(t, acmartGridDocument(), words)
	if !strings.Contains(output, "#grid(columns: (1fr, 1fr, 1fr)") {
		t.Errorf("the grid must still win over one-name-per-line groups:\n%s", output)
	}
	for _, name := range names {
		if strings.Count(output, name) != 1 {
			t.Errorf("author %q must print once, in the grid:\n%s", name, output)
		}
	}
}

// fusedWords: recorded page-1 words at (x, y), one glyph a character at 5pt wide, each
// glyph at 10pt except the characters at the indexes in small (7pt and raised: a fused script mark),
// passed through pagesetup.WirePage as a stored page is.
func fusedWords(t *testing.T, words []fusedWord) []pagesetup.LayoutWord {
	t.Helper()
	wire := map[string]any{"words": []any{}, "glyphs": []any{}}
	count := 0
	for _, word := range words {
		links := []any{}
		for index, char := range []rune(word.text) {
			count++
			id := fmt.Sprintf("g%d", count)
			size, baseline := 10.0, word.y+9
			if slices.Contains(word.small, index) {
				size, baseline = 7, word.y+5.4
			}
			wire["glyphs"] = append(wire["glyphs"].([]any), map[string]any{"id": id, "size": size, "text": string(char),
				"baseline": []any{word.x + float64(index)*5, baseline}})
			links = append(links, map[string]any{"glyph": id})
		}
		width := float64(len([]rune(word.text))) * 5
		wire["words"] = append(wire["words"].([]any), map[string]any{"text": word.text, "characters_to_glyphs": links,
			"boxes": []any{[]any{word.x, word.y, word.x + width, word.y + 9}}})
	}
	data, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	var page pagesetup.LayoutPageWire
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatal(err)
	}
	return pagesetup.WirePage(page).Words
}

type fusedWord struct {
	text  string
	x, y  float64
	small []int
}

// elsarticle prints the names in one line with their marks fused ("D’Onofrioa," its "a" a
// smaller glyph), and the e-mail footnote prints them again, wrapping after the first
// (test/cases/20261215-author-rows): the names are read on the author line, so the shared
// list stands as printed, not rows read off the footnote's wrap.
func TestFusedAuthorMarksReadOnTheAuthorLine(t *testing.T) {
	names := []string{"Giuseppe D’Onofrio", "Petr Lansky", "Massimiliano Tamborrino"}
	words := fusedWords(t, []fusedWord{
		{"Giuseppe", 100, 100, nil}, {"D’Onofrioa,", 145, 100, []int{9}},
		{"Petr", 204, 100, nil}, {"Lanskyb,", 228, 100, []int{6}},
		{"Massimiliano", 272, 100, nil}, {"Tamborrinoc", 336, 100, []int{10}},
		{"(Giuseppe", 100, 600, nil}, {"D’Onofrio),", 150, 600, nil},
		{"(Petr", 100, 612, nil}, {"Lansky),", 130, 612, nil}, {"(Massimiliano", 300, 612, nil},
		{"Tamborrino)", 100, 624, nil},
	})
	blocks := []map[string]any{paragraphOf("title", "A Study")}
	authors := []any{}
	for index, name := range names {
		affiliation := fmt.Sprintf("Institute %d", index+1)
		authors = append(authors, map[string]any{"name": name, "affiliations": []any{affiliation}, "emails": []any{}})
		blocks = append(blocks, paragraphOf(fmt.Sprintf("name%d", index), name), paragraphOf(fmt.Sprintf("aff%d", index), affiliation))
	}
	document := frontDocument(blocks, nil, map[string]any{"title": "A Study", "authors": authors})
	output := renderWithWords(t, document, words)
	if strings.Contains(output, "#grid(") || !strings.Contains(output, "#align(center)["+strings.Join(names, ", ")+"]") {
		t.Errorf("the names must print in one shared list as on the author line:\n%s", output)
	}
}

// authorInlineIconSpan: an author's inline icon as the model records it (a 9pt square with no
// depth, using the SVG asset bar of withSVG), linked when link is not empty.
func authorInlineIconSpan(link string) map[string]any {
	span := map[string]any{
		"id": "icon", "type": "image", "asset": "bar",
		"width_sp": int64(589824), "height_sp": int64(589822), "depth_sp": int64(0),
		"source": "Orcid-ID.png", "alt": "ORCID iD",
	}
	if link != "" {
		span["external_link"] = link
	}
	return span
}

func withAuthorIcon(document map[string]any) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><circle cx="9" cy="9" r="9"/></svg>`)
	encoded := mediamodel.Encoded(svg, "image/svg+xml")
	document["block_order"] = []any{}
	document["assets"] = map[string]any{
		"status": "source_verified",
		"items": map[string]any{
			"bar": map[string]any{
				"schema_version": mediamodel.MediaVersion,
				"sha256":         encoded["sha256"],
				"metadata":       map[string]any{},
				"representations": map[string]any{
					"original": encoded,
					"typst":    encoded,
				},
			},
		},
	}
}

// An author's recorded inline image (papers2/0351's ORCID icon) prints in the shared author
// list at its recorded size and baseline, with its recorded link; an author without one prints
// exactly as before.
func TestAuthorInlineImagePrintsInSharedList(t *testing.T) {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
	}}
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), text(" "), authorInlineIconSpan("l1"), text(", Alan Turing"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine,
		paragraphOf("aff", "Engine Lab")}, nil, authors)
	withAuthorIcon(document)
	document["external_links"] = map[string]any{"items": map[string]any{
		"l1": map[string]any{"href": "https://orcid.org/0000-0002-1825-0097"},
	}}
	output, _ := renderTest(t, document)
	want := `#box(width: 8.97pt, height: 0pt)[#place(bottom + left)[#box(width: 8.97pt, height: 8.97pt, baseline: 0.0pt)[#link("https://orcid.org/0000-0002-1825-0097")[#image(`
	if !strings.Contains(output, "Ada Lovelace"+want) || strings.Count(output, "#image(") != 1 {
		t.Errorf("the author's inline image must print once, at its recorded size, on the author:\n%s", output)
	}
	if !strings.Contains(output, `alt: "ORCID iD"`) {
		t.Errorf("the inline image keeps its recorded alt text:\n%s", output)
	}
	if !strings.Contains(output, ", Alan Turing") {
		t.Errorf("the author without an image still prints in the list:\n%s", output)
	}

	plain := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Ada Lovelace, Alan Turing"),
		paragraphOf("aff", "Engine Lab")}, nil, authors)
	output, _ = renderTest(t, plain)
	if strings.Contains(output, "#image(") || !strings.Contains(output, "#align(center)[Ada Lovelace, Alan Turing]") {
		t.Errorf("authors without recorded images must print as before:\n%s", output)
	}
}

// An author's recorded affiliation marks after an inline image print after the image, in the
// order the model records them (papers2/0351: the ORCID icon precedes ",1,2").
func TestAuthorMarksAfterInlineImagePrintInOrder(t *testing.T) {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
	}}
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), text(" "), authorInlineIconSpan(""), text(" ,"), text("1,2"), text(", Alan Turing"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine,
		paragraphOf("aff", "Engine Lab")}, nil, authors)
	withAuthorIcon(document)
	output, _ := renderTest(t, document)
	imageAt := strings.Index(output, `Ada Lovelace#box(width: 8.97pt, height: 0pt)[#place(bottom + left)[#box(width: 8.97pt, height: 8.97pt, baseline: 0.0pt)[#image(`)
	markAt := strings.Index(output, `#super[1,2], Alan Turing`)
	if imageAt < 0 || markAt < imageAt {
		t.Errorf("the marks recorded after the image must print after it, before the next author:\n%s", output)
	}

	bare := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Ada Lovelace, Alan Turing"),
		paragraphOf("aff", "Engine Lab")}, nil, authors)
	output, _ = renderTest(t, bare)
	if !strings.Contains(output, "#align(center)[Ada Lovelace, Alan Turing]") || strings.Contains(output, "#super[") {
		t.Errorf("authors without recorded marks print as before:\n%s", output)
	}
}

// An author's recorded inline image prints in the per-author grid path too (one cell per
// author), once, at its recorded size.
func TestAuthorInlineImagePrintsInGrid(t *testing.T) {
	brk := map[string]any{"type": "line_break"}
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"VRAR Lab, Darmstadt"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"Fraunhofer Inst, Darmstadt"}, "emails": []any{}},
		map[string]any{"name": "Grace Hopper", "affiliations": []any{"VRAR Lab, Darmstadt"}, "emails": []any{}},
	}}
	block := map[string]any{"id": "auth", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), text(" "), authorInlineIconSpan(""), brk, text("VRAR Lab, Darmstadt"), brk,
		text("Alan Turing"), brk, text("Fraunhofer Inst, Darmstadt"), brk,
		text("Grace Hopper"), brk, text("VRAR Lab, Darmstadt"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), block}, nil, authors)
	withAuthorIcon(document)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "#grid(columns: (1fr, 1fr, 1fr)") {
		t.Errorf("per-author blocks must still print as a grid:\n%s", output)
	}
	if !strings.Contains(output, "Ada Lovelace#box(width: 8.97pt, height: 0pt)[#place(bottom + left)[#box(width: 8.97pt, height: 8.97pt, baseline: 0.0pt)[#image(") ||
		strings.Count(output, "#image(") != 1 {
		t.Errorf("the author's inline image must print once in the grid:\n%s", output)
	}
}

// The grid measures a line against the document's own text width and size, not a hardcoded
// A4/11pt line: a wide page fits the four columns, the default A4 narrows a cell with a long
// word to three, and larger type narrows it further until the blocks stack.
func TestPerAuthorGridColumnsScaleWithPageWidthAndTextSize(t *testing.T) {
	names := layoutRowNames[:4]
	affiliations := []string{"Electroencephalography", layoutRowAffils[1], layoutRowAffils[2], layoutRowAffils[3]}
	document := perAuthorFixture(names, affiliations, []string{"", "", "", ""})
	cases := []struct {
		name string
		page pagesetup.PageSetup
		want string
	}{
		{"wide page", pagesetup.PageSetup{Width: 907.08, Left: 0, Right: 0, TextSize: 11}, "#grid(columns: (1fr, 1fr, 1fr, 1fr)"},
		{"default A4", pagesetup.PageSetup{Width: 453.54, Left: 0, Right: 0, TextSize: 11}, "#grid(columns: (1fr, 1fr, 1fr)"},
		{"large type", pagesetup.PageSetup{Width: 453.54, Left: 0, Right: 0, TextSize: 22}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			output := renderWithPage(t, document, tc.page)
			if tc.want == "" {
				if strings.Contains(output, "#grid(") {
					t.Errorf("larger type must narrow the grid to stacked blocks:\n%s", output)
				}
				return
			}
			if !strings.Contains(output, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, output)
			}
		})
	}
}

// Author names are searched monotonically through the page-1 layout words: a title word run
// matching a later author's name must not bind that author's box, so the rows stay in author
// order and print as the 2+2 grid they are.
func TestAuthorLayoutNameSearchIsMonotonic(t *testing.T) {
	names := layoutRowNames[:4]
	title, _ := flowLineWords("Edsger Dijkstra", 100, 80)
	rows := layoutWordsAt(names, []float64{120, 300, 120, 300}, []float64{100, 100, 160, 160})
	words := append(title, rows...)
	document := perAuthorFixture(names, layoutRowAffils[:4], []string{"", "", "", ""})
	output := renderWithWords(t, document, words)
	if !strings.Contains(output, "#grid(columns: (1fr, 1fr), column-gutter: 0.5em, row-gutter: 1em, ") {
		t.Errorf("monotonic name search must read the 2+2 rows:\n%s", output)
	}
}

// An author's recorded inline image with a nonzero depth is moved down by its scaled depth,
// matching the writer's inline image baseline; a zero depth keeps the exact output (the
// existing inline-image tests check it).
func TestAuthorInlineImageOffsetsRecordedDepth(t *testing.T) {
	iconDocument := func(icon map[string]any) map[string]any {
		authors := map[string]any{"title": "A Study", "authors": []any{
			map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
		}}
		authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
			text("Ada Lovelace"), text(" "), icon,
		}}
		document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine,
			paragraphOf("aff", "Engine Lab")}, nil, authors)
		withAuthorIcon(document)
		return document
	}
	icon := authorInlineIconSpan("")
	icon["depth_sp"] = int64(131072) // 2pt
	output, _ := renderTest(t, iconDocument(icon))
	want := `#box(width: 8.97pt, height: 0pt)[#place(bottom + left, dy: 1.99pt)[#box(width: 8.97pt, height: 8.97pt, baseline: 1.99pt)[#image(`
	if !strings.Contains(output, want) {
		t.Errorf("want %q in:\n%s", want, output)
	}

	scaled := authorInlineIconSpan("")
	scaled["depth_sp"] = int64(131072) // 2pt
	output = renderWithPage(t, iconDocument(scaled), pagesetup.PageSetup{Width: 8, Left: 0, Right: 0, TextSize: 11})
	want = `#box(width: 8pt, height: 0pt)[#place(bottom + left, dy: 1.78pt)[#box(width: 8.0pt, height: 8.0pt, baseline: 1.78pt)[#image(`
	if !strings.Contains(output, want) {
		t.Errorf("want scaled depth %q in:\n%s", want, output)
	}
}

// An author's recorded inline image prints in the layout line-group path too (names printed
// line by line), once, at its recorded size.
func TestAuthorInlineImagePrintsInLineGroups(t *testing.T) {
	names := []string{"Alice", "Bob"}
	line1, _ := flowLineWords("Alice", 100, 100)
	line2, _ := flowLineWords("Bob", 100, 120)
	words := append(line1, line2...)
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Alice"), text(" "), authorInlineIconSpan(""), text(", Bob"),
	}}
	authors := []any{}
	for _, name := range names {
		authors = append(authors, map[string]any{"name": name, "affiliations": []any{}, "emails": []any{}})
	}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine}, nil,
		map[string]any{"title": "A Study", "authors": authors})
	withAuthorIcon(document)
	output := renderWithWords(t, document, words)
	if strings.Contains(output, "#grid(") {
		t.Errorf("line groups must not print a grid:\n%s", output)
	}
	if !strings.Contains(output, "Alice#box(width: 8.97pt, height: 0pt)[#place(bottom + left)[#box(width: 8.97pt, height: 8.97pt, baseline: 0.0pt)[#image(") ||
		strings.Count(output, "#image(") != 1 {
		t.Errorf("the author's inline image must print once in the line groups:\n%s", output)
	}
}
