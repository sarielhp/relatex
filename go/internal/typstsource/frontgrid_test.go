package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// layoutWordsAt: layout words for names, each word's box centred at centre on the line y
// (the word's text, its width at 6pt a character): the recorded page-1 boxes a test hands
// the exporter, as rounds of (name, centre, y).
func layoutWordsAt(names []string, centres []float64, ys []float64) []layoutWord {
	words := []layoutWord{}
	for index, name := range names {
		x := centres[index]
		for _, token := range strings.Fields(name) {
			width := float64(len([]rune(token))) * 6
			words = append(words, layoutWord{Text: token, Boxes: [][]float64{{x - width/2, ys[index], x + width/2, ys[index] + 9}}})
			x += width + 3
		}
	}
	return words
}

// renderWithWords: renderTest with page-1 layout words handed to the exporter.
func renderWithWords(t *testing.T, document map[string]any, words []layoutWord) string {
	t.Helper()
	doc := paperdoc.FromMap(document)
	e := &exporter{document: doc, rawDoc: document, nodes: doc.Nodes, directory: t.TempDir(), root: testRoot, math: &mathWriter{}, firstWords: words}
	e.index()
	output, _ := e.render(), e.placed
	return output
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
	if !strings.Contains(output, "#grid(columns: (1fr, 1fr, 1fr)") {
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
func flowLineWords(text string, x, y float64) ([]layoutWord, float64) {
	words := []layoutWord{}
	for _, token := range strings.Fields(text) {
		width := float64(len([]rune(token))) * 6
		words = append(words, layoutWord{Text: token, Boxes: [][]float64{{x, y, x + width, y + 9}}})
		x += width + 3
	}
	return words, x - 3
}

var layoutRowNames = []string{"Ada Lovelace", "Alan Turing", "Grace Hopper", "Edsger Dijkstra", "Barbara Liskov", "Donald Knuth"}
var layoutRowAffils = []string{"Lab Alpha", "Lab Bravo", "Lab Charlie", "Lab Delta", "Lab Echo", "Lab Foxtrot"}

// Per-author blocks the layout sets in rows 3+2+1 (papers/0169, the IEEEtran case): the
// writer prints those rows in one grid, short rows padded with empty leading cells
// (right-standing), every author once and in order.
func TestPerAuthorLayoutRowsPrintAsPaddedGrid(t *testing.T) {
	names := layoutRowNames
	centres := []float64{120, 300, 480, 210, 390, 300}
	ys := []float64{100, 100, 100, 160, 160, 220}
	words := layoutWordsAt(names, centres, ys)
	document := perAuthorFixture(names, layoutRowAffils, []string{"", "", "", "", "", ""})
	output := renderWithWords(t, document, words)
	if !strings.Contains(output, "#grid(columns: (1fr, 1fr, 1fr), column-gutter: 0.5em, row-gutter: 1em, ") {
		t.Errorf("layout rows 3+2+1 must print a three-column grid:\n%s", output)
	}
	for _, want := range []string{"[], [#align(center)[Edsger Dijkstra", "[], [], [#align(center)[Donald Knuth"} {
		if !strings.Contains(output, want) {
			t.Errorf("short rows must pad their leading cells empty, want %q in:\n%s", want, output)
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
// heuristic stands (a flowing three-column grid, no padding).
func TestMixedLayoutPerAuthorKeepsHeuristicGrid(t *testing.T) {
	names := layoutRowNames[:4]
	first, end := flowLineWords("Ada Lovelace Alan Turing", 100, 100)
	third, _ := flowLineWords("Grace Hopper", end+63, 100)
	fourth, _ := flowLineWords("Edsger Dijkstra", 100, 160)
	words := append(append(first, third...), fourth...)
	document := perAuthorFixture(names, layoutRowAffils[:4], []string{"ada@x.org", "alan@x.org", "grace@x.org", "edsger@x.org"})
	output := renderWithWords(t, document, words)
	if !strings.Contains(output, "#grid(columns: (1fr, 1fr, 1fr), column-gutter: 0.5em, row-gutter: 1em, ") {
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
// short last row): the cells print in those rows, the short row padded on the left.
func TestGroupedAuthorGridLeaderRowsPadShortRow(t *testing.T) {
	names := []string{"Mengze Hong", "Di Jiang", "Chen Jason Zhang", "Zichang Guo", "Yawen Li", "Jun Chen"}
	centres := []float64{130, 130, 260, 260, 470, 130}
	ys := []float64{100, 114, 100, 114, 100, 150}
	words := layoutWordsAt(names, centres, ys)
	output := renderWithWords(t, acmartGridDocument(), words)
	if !strings.Contains(output, "[], [], [#align(center)[Jun Chen") {
		t.Errorf("the short leader row must pad its leading cells empty:\n%s", output)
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
	comma := layoutWord{Text: ",", Boxes: [][]float64{{300, 105, 303, 109}}}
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
