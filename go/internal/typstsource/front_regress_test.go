package typstsource

import (
	"strings"
	"testing"
)

// Equations after the abstract of a paper whose introduction has no section (papers/0115, 1179):
// a display whose words are single symbols and a number tag is no author block.
func TestEquationAfterAbstractIsNotAnAuthorBlock(t *testing.T) {
	front := map[string]any{"title": "A Study", "abstract_blocks": []any{"abs"}, "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
	}}
	equation := map[string]any{"id": "eq", "type": "display_math", "content": []any{mathSpan("f"), text(" (1)")}}
	formula := map[string]any{"id": "f", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>f</mi><mo>=</mo><mi>g</mi></math>`}
	letters := map[string]any{"id": "pl", "type": "paragraph", "content": []any{text("a b c")}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), paragraphOf("names", "Ada Lovelace"),
		paragraphOf("abs", "We prove a theorem."), equation, letters}, []map[string]any{formula}, front)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "f = g") || !strings.Contains(output, "a b c") {
		t.Errorf("the equation and the letter paragraph after the abstract must print:\n%s", output)
	}
}

// Affiliation paragraphs and the e-mail line before the abstract still give way to the author block.
func TestAffiliationAndMailBeforeAbstractAreConsumed(t *testing.T) {
	front := map[string]any{"title": "A Study", "abstract_blocks": []any{"abs"}, "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab, London"}, "emails": []any{"ada@example.org"}},
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), paragraphOf("names", "Ada Lovelace"),
		paragraphOf("aff", "Engine Lab, London"), paragraphOf("mail", "e-mail: ada@example.org"), paragraphOf("abs", "We prove.")}, nil, front)
	output, _ := renderTest(t, document)
	if strings.Count(output, "Engine Lab") != 1 || strings.Count(output, `ada\@example.org`) != 1 {
		t.Errorf("affiliation and address print once:\n%s", output)
	}
}

// A title set over several blocks keeps the space between them (papers/0101, 0157).
func TestTitleBlocksKeepTheirSpace(t *testing.T) {
	front := map[string]any{"title": "Concentration for Matrices"}
	document := frontDocument([]map[string]any{paragraphOf("t1", "Concentration"), paragraphOf("t2", "for Matrices"),
		paragraphOf("a", "A paragraph.")}, nil, front)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "strong[Concentration for Matrices]") {
		t.Errorf("title words glued:\n%s", output)
	}
}

// Only marks the model printed appear (papers/0157, papers2/0252, papers6/1525): a word after a
// name is no mark, an address is not numbered by the writer, a symbol mark stays, and every author
// of a block that lists several names gets the mark printed after its name.
func TestMarksAreOnlyThosePrinted(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"The Academic College", "Tel-Aviv, Israel"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"The Academic College", "Tel-Aviv, Israel"}, "emails": []any{}},
		map[string]any{"name": "Grace Hopper", "affiliations": []any{"Navy"}, "emails": []any{}},
	}}
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), mathSpan("m1"), text(", Alan Turing The Academic College"), text(", Grace Hopper"), mathSpan("m3"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), names,
		paragraphOf("aff2", "Tel-Aviv, Israel"), paragraphOf("aff3", "Navy")}, []map[string]any{markNode("m1", "∗"), markNode("m3", "3")}, front)
	output, _ := renderTest(t, document)
	for _, want := range []string{`Ada Lovelace#super[$"∗"$], Alan Turing The Academic College, Grace Hopper$""^(3)$ \ Tel-Aviv, Israel \ Navy]`} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q in:\n%s", want, output)
		}
	}
	if strings.Contains(output, "#super[The") || strings.Contains(output, "#super[1]") || strings.Contains(output, "#super[2]") {
		t.Errorf("a mark the source did not print:\n%s", output)
	}
}

// A body paragraph that merely mentions an author's address is body text; only the line of a mark
// and the address is the author block's.
func TestMailInProseIsBodyText(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{"ada@example.org"}},
	}}
	prose := paragraphOf("prose", "Write to ada@example.org")
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), paragraphOf("names", "Ada Lovelace")}, []map[string]any{prose}, front)
	document["nodes"].(map[string]any)["section"].(map[string]any)["children"] = []any{"prose"}
	output, _ := renderTest(t, document)
	if strings.Count(output, "Write to ada") != 1 {
		t.Errorf("a prose mention of the address is body text:\n%s", output)
	}
}

// An author block that sets name, address and e-mail in nested grids (papers6/1454): the address
// is text the block printed, so the author block prints it; nothing the block printed is lost.
func TestAffiliationInANestedGridIsPrinted(t *testing.T) {
	cell := func(spans ...map[string]any) any {
		content := []any{}
		for _, span := range spans {
			content = append(content, span)
		}
		return map[string]any{"content": content}
	}
	grid := func(cells ...any) map[string]any {
		return map[string]any{"type": "table_grid", "grid": map[string]any{"cells": cells}}
	}
	front := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab, London", "Strand 4040"}, "emails": []any{"ada@example.org"}},
	}}
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{grid(
		cell(text("Ada Lovelace")),
		cell(grid(cell(text("Engine Lab, London")), cell(text("Strand 4040")))),
		cell(text("ada@example.org")),
	)}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), names, paragraphOf("abs", "We prove.")}, nil, front)
	output, _ := renderTest(t, document)
	if strings.Count(output, "Engine Lab, London \\ Strand 4040") != 1 || strings.Count(output, `ada\@example.org`) != 1 {
		t.Errorf("the nested address and the e-mail print once:\n%s", output)
	}
}

// Labels come only from the mark the model printed with the affiliation (papers6/1231, llncs):
// the authors' marks are not in the order of their affiliations, so no position computes one.
func TestAffiliationLabelsComeFromTheirOwnMarks(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Warsaw University", "IDEAS Institute", "Gdansk University"}, "emails": []any{}},
	}}
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{text("Ada Lovelace"), mathSpan("m1")}}
	mark := func(id, value string) map[string]any { return markNode(id, value) }
	blocks := []map[string]any{paragraphOf("title", "A Study"), names,
		{"id": "a1", "type": "paragraph", "content": []any{mathSpan("n1"), text(" IDEAS Institute")}},
		{"id": "a2", "type": "paragraph", "content": []any{mathSpan("n2"), text(" Warsaw University")}},
		paragraphOf("a3", "Gdansk University")}
	document := frontDocument(blocks, []map[string]any{mark("m1", "1,2,3"), mark("n1", "1"), mark("n2", "2")}, front)
	output, _ := renderTest(t, document)
	want := `#align(center)[Warsaw University \ IDEAS Institute \ Gdansk University]`
	for _, label := range []string{`$""^(1)$ IDEAS Institute`, `$""^(2)$ Warsaw University`} {
		if !strings.Contains(output, label) {
			t.Errorf("want %q in:\n%s", label, output)
		}
	}
	if strings.Contains(output, "#super[3]") || strings.Contains(output, want) {
		t.Errorf("an affiliation without a printed mark prints none, and none is computed by position:\n%s", output)
	}
}

// An author block set as a grid (papers5/1397): the last author's mark run *,1,2 ends the first
// row, an empty row follows, the affiliation's own mark opens the next. A mark run never
// carries across rows, so the affiliation is labeled by its own mark only; within a row, a mark
// cell beside its text and two marks of one affiliation still label it.
func TestAffiliationMarksDoNotCarryAcrossGridRows(t *testing.T) {
	cell := func(row int, spans ...map[string]any) any {
		content := []any{}
		for _, span := range spans {
			content = append(content, span)
		}
		return map[string]any{"row": int64(row), "column": int64(0), "content": content}
	}
	front := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Institute of Science", "Center for Studies", "Lab of Engines"}, "emails": []any{}},
	}}
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{map[string]any{"type": "table_grid", "grid": map[string]any{"cells": []any{
		cell(0, text("Ada Lovelace"), mathSpan("m1")),
		cell(1),
		cell(2, mathSpan("n1"), text("Institute of Science")),
		cell(3, mathSpan("n2")), cell(3, text("Center for Studies")),
		cell(4, mathSpan("n3"), mathSpan("n4"), text("Lab of Engines")),
	}}}}}
	marks := []map[string]any{markNode("m1", "*,1,2"), markNode("n1", "1"), markNode("n2", "2"), markNode("n3", "3"), markNode("n4", "4")}
	output, _ := renderTest(t, frontDocument([]map[string]any{paragraphOf("title", "A Study"), names}, marks, front))
	for _, want := range []string{`$""^(1)$ Institute of Science`, `$""^(2)$ Center for Studies`, `$""^(3)$#super[,]$""^(4)$ Lab of Engines`} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q in:\n%s", want, output)
		}
	}
	if strings.Count(output, "*,1,2") != 1 {
		t.Errorf("the author's mark run prints once, on the author line:\n%s", output)
	}
}

// amsart's address block names (papers4/1084): a front "affiliation" that is only an author's name
// (with a colon or a degree) is no affiliation and prints nothing under the author line.
func TestAffiliationThatIsAnAuthorNameIsDropped(t *testing.T) {
	front := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Ada Lovelace:", "Engine Lab"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"Alan Turing, Ph. D.", "Engine Lab"}, "emails": []any{}},
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Ada Lovelace and Alan Turing"), paragraphOf("lab", "Engine Lab")}, nil, front)
	output, _ := renderTest(t, document)
	if strings.Contains(output, "Lovelace:") || strings.Contains(output, "Ph. D.") || strings.Count(output, "Engine Lab") != 1 {
		t.Errorf("author names are no affiliations:\n%s", output)
	}
}

// A title set by hand (decision 216) stays the paragraph the text prints, in its own letters and place.
func TestATitleSetByHandStaysAParagraph(t *testing.T) {
	blocks := []map[string]any{paragraphOf("t", "Paths under catastrophes"), paragraphOf("a", "Ada Lovelace")}
	plain, _ := renderTest(t, frontDocument(blocks, nil, nil))
	named, _ := renderTest(t, frontDocument(blocks, nil, map[string]any{"title": "Paths under catastrophes", "title_blocks": []any{"t"},
		"title_inferred": true, "authors": []any{}}))
	if plain != named {
		t.Errorf("the title changed the text:\n%s\n---\n%s", plain, named)
	}
}
