package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

func authorEntry(name string, affiliations ...any) map[string]any {
	return map[string]any{"name": name, "affiliations": affiliations, "emails": []any{}}
}

func superText(value string) map[string]any {
	return map[string]any{"type": "text", "text": value, "script": "super"}
}

func wantAll(t *testing.T, output string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(output, want) {
			t.Errorf("want %q in:\n%s", want, output)
		}
	}
}

// Text the front matter does not hold (a second department of one name, papers4/0935) prints with the author blocks as
// recorded, line for line.
func TestAuthorBlocksPrintAsRecordedWhereTheFrontMatterLosesText(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{authorEntry("Ada Lovelace", "Engine Lab"), authorEntry("Alan Turing", "Engine Lab")}}
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), superText("1"), text(" and Alan Turing"), superText("2"), breakSpan(),
		superText("1"), text("Engine Lab"), breakSpan(), superText("2"), text("Engine Lab"),
	}}
	output, _ := renderTest(t, frontDocument([]map[string]any{paragraphOf("title", "A Study"), names}, nil, front))
	if strings.Count(output, "Engine Lab") != 2 {
		t.Errorf("both departments print:\n%s", output)
	}
	wantAll(t, output, ` and Alan Turing`, ` \ `)
}

// The cells of an author's tabular that hold several lines are the authors' entries (papers/0094).
func TestTabularCellsOfSeveralLinesAreAuthorEntries(t *testing.T) {
	cell := func(row, column int64, name, place string) map[string]any {
		return map[string]any{"row": row, "column": column, "colspan": int64(1), "rowspan": int64(1), "content": []any{text(name), breakSpan(), text(place)}}
	}
	front := map[string]any{"title": "A Study", "authors": []any{authorEntry("Ada Lovelace", "London")}}
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{map[string]any{"type": "table_grid", "grid": map[string]any{
		"cells": []any{cell(0, 0, "Ada Lovelace", "London"), cell(0, 1, "London Ada", "London")}}}}}
	output, _ := renderTest(t, frontDocument([]map[string]any{paragraphOf("title", "A Study"), names}, nil, front))
	wantAll(t, output, "#grid(columns: (1fr, 1fr)", `[Ada Lovelace \ London]`, `[London Ada \ London]`)
}

// Each labelled affiliation stands on a line of its own where the model holds no break before its label (papers/0136);
// a list that goes on after a comma stays one line (papers2/0273).
func TestLabelledAffiliationsStandOnTheirOwnLines(t *testing.T) {
	for joint, want := range map[string]string{"": `Engine Lab \ #super(typographic: true)[2]College`, ", ": `Engine Lab, #super(typographic: true)[2]College`} {
		front := map[string]any{"title": "A Study", "authors": []any{authorEntry("Ada Lovelace", "Engine Lab"), authorEntry("Alan Turing", "College")}}
		names := map[string]any{"id": "names", "type": "paragraph", "content": []any{
			text("Ada Lovelace"), superText("1"), text(" and Alan Turing"), superText("2"), breakSpan(),
			superText("1"), text("Engine Lab" + joint), superText("2"), text("College"), breakSpan(), text("College"),
		}}
		output, _ := renderTest(t, frontDocument([]map[string]any{paragraphOf("title", "A Study"), names}, nil, front))
		wantAll(t, output, want)
	}
}

// A note the model has no call of is the author's whose name page 1 prints its symbol after (papers/0136), and prints
// no mark in the title, after which the page has none.
func TestUncalledNoteGoesToTheAuthorThePageMarks(t *testing.T) {
	word := func(text string, left, top float64) pagesetup.LayoutWord {
		return pagesetup.LayoutWord{Text: text, Boxes: [][]float64{{left, top, left + 40, top + 10}}}
	}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), paragraphOf("names", "Ada Lovelace, Alan Turing")},
		[]map[string]any{{"id": "n", "type": "note", "number": "⋆", "children": []any{"np"}}, paragraphOf("np", "Fellow of the college.")},
		map[string]any{"title": "A Study", "authors": []any{authorEntry("Ada Lovelace"), authorEntry("Alan Turing")}})
	document["note_order"] = []any{"n"}
	names := document["nodes"].(map[string]any)["names"].(map[string]any)
	names["content"] = []any{text("Ada Lovelace"), text(", "), text("Alan Turing")}
	words := func(ada string) []pagesetup.LayoutWord {
		return []pagesetup.LayoutWord{word("A", 100, 50), word("Study", 150, 50), word("Ada", 100, 80), word(ada, 145, 80),
			word("Alan", 190, 80), word("Turing", 235, 80)}
	}
	wantAll(t, renderWithWords(t, document, words("Lovelace⋆,")), "strong[A Study]", `Ada Lovelace#footnote(numbering: _ => "⋆")[Fellow of the college.]`)
	wantAll(t, renderWithWords(t, document, words("Lovelace,")), `strong[A Study#footnote(numbering: _ => "")[#super[⋆] Fellow of the college.]]`)
}

// A block that prints every author's name is the authors' whatever else it holds (papers5/1206's "1st"), and is
// centred with them.
func TestBlockNamingEveryAuthorIsTheAuthors(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{authorEntry("Ada Lovelace"), authorEntry("Alan Turing")}}
	line := "1st Ada Lovelace the first " + strings.Repeat("of many ", 25) + "and 2nd Alan Turing"
	output, _ := renderTest(t, frontDocument([]map[string]any{paragraphOf("title", "A Study"), paragraphOf("names", line)}, nil, front))
	wantAll(t, output, "#align(center)[1st Ada Lovelace the first of many")
}

// A line between two author blocks belongs to them though the front matter does not hold it (papers5/1289's address of
// the first author), and two names over one affiliation are one entry.
func TestLinesBetweenAuthorBlocksPrintInPlace(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{authorEntry("Ada Lovelace", "Engine Lab"),
		authorEntry("Alan Turing", "Computing Office"), authorEntry("Charles Babbage", "Computing Office")}}
	output, _ := renderTest(t, frontDocument([]map[string]any{paragraphOf("title", "A Study"), paragraphOf("a1", "Ada Lovelace"),
		paragraphOf("a2", "ada at example.org"), paragraphOf("a3", "Engine Lab"), paragraphOf("b1", "Alan Turing"),
		paragraphOf("b2", "Charles Babbage"), paragraphOf("b3", "Computing Office")}, nil, front))
	wantAll(t, output, `[#align(center)[Ada Lovelace \ ada at example.org \ Engine Lab]]`, `[#align(center)[Alan Turing \ Charles Babbage \ Computing Office]]`)
}

// The front matter may run an affiliation's number into its first word (papers4/0880): the label prints raised.
func TestFusedAffiliationLabelIsRaised(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{authorEntry("Ada Lovelace", "1Engine Lab")}}
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{text("Ada Lovelace"), superText("1"), breakSpan(), superText("1"), text("Engine Lab")}}
	output, _ := renderTest(t, frontDocument([]map[string]any{paragraphOf("title", "A Study"), names}, nil, front))
	wantAll(t, output, `Ada Lovelace#super(typographic: true)[1] \ #super(typographic: true)[1]Engine Lab`)
}

// Names with nothing under them, parted as \and or \qquad parts them, are a line of names with the page's own space
// between them and no comma (papers5/1263, papers5/1185); set wider apart they keep their columns (papers4/1159).
func TestNamesAloneAreALineUnlessWideApart(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{authorEntry("Ada Lovelace"), authorEntry("Alan Turing")}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), paragraphOf("a", "Ada Lovelace"), paragraphOf("b", "Alan Turing")}, nil, front)
	word := func(text string, left float64) pagesetup.LayoutWord {
		return pagesetup.LayoutWord{Text: text, Boxes: [][]float64{{left, 80, left + 36, 90}}}
	}
	render := func(gap float64) string {
		return renderWithWords(t, document, []pagesetup.LayoutWord{word("Ada", 100), word("Lovelace", 140), word("Alan", 176+gap), word("Turing", 216+gap)})
	}
	wantAll(t, render(28), "#align(center)[Ada Lovelace#h(28pt, weak: true)Alan Turing]")
	wantAll(t, render(60), "[#align(center)[Ada Lovelace]], [#align(center)[Alan Turing]]")
}

// Lines of names parted by \and break where the page breaks them, and keep a comma the page prints (papers3/0790).
func TestNamesAloneKeepThePagesLinesAndCommas(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{authorEntry("Ada Lovelace"), authorEntry("Alan Turing"), authorEntry("Carl Dahl")}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), paragraphOf("a", "Ada Lovelace,"), paragraphOf("b", "Alan Turing"), paragraphOf("c", "Carl Dahl")}, nil, front)
	word := func(text string, left, top float64) pagesetup.LayoutWord {
		return pagesetup.LayoutWord{Text: text, Boxes: [][]float64{{left, top, left + 36, top + 10}}}
	}
	output := renderWithWords(t, document, []pagesetup.LayoutWord{word("Ada", 100, 80), word("Lovelace,", 140, 80), word("Alan", 204, 80), word("Turing", 244, 80),
		word("Carl", 150, 94), word("Dahl", 190, 94)})
	wantAll(t, output, `#align(center)[Ada Lovelace,#h(28pt, weak: true)Alan Turing \ Carl Dahl]`)
}

// Recorded author lines stand at the page's own pitch, their raised formula marks at no height (papers/0098).
func TestRecordedAuthorLinesKeepThePagesPitch(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{authorEntry("Ada Lovelace", "Engine Lab"), authorEntry("Alan Turing")}}
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{text("Ada Lovelace"), mathSpan("m"), text(" (Engine Lab)"), breakSpan(), text("Alan Turing")}}
	word := func(text string, left, top float64) pagesetup.LayoutWord {
		return pagesetup.LayoutWord{Text: text, Boxes: [][]float64{{left, top, left + 36, top + 10}}}
	}
	mark := map[string]any{"id": "m", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi></mi><mn>1</mn></msup></math>`}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), names}, []map[string]any{mark}, front)
	output := renderWithWords(t, document, []pagesetup.LayoutWord{word("Ada", 100, 80), word("Lovelace", 140, 80), word("Alan", 100, 94), word("Turing", 140, 94)})
	wantAll(t, output, "#align(center)[#set par(leading: ", `Ada Lovelace#box(height: 0pt, clip: false)[$""^1$]`, ` (Engine Lab) \ Alan Turing]`)
}
