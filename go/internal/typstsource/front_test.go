package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

func TestTitleWithInlineMathPrecedesAuthors(t *testing.T) {
	title := map[string]any{"id": "title", "type": "paragraph", "content": []any{
		text("Production of "), map[string]any{"type": "math", "node": "z"},
	}}
	formula := map[string]any{"id": "z", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>𝑍</mi><mi>𝑐</mi></msub><mo>(</mo><mn>3900</mn><mo>)</mo></math>`}
	document := testDocument(nil, []map[string]any{title, formula, paragraphOf("author", "A. Author")}, nil)
	nodes := document["nodes"].(map[string]any)
	nodes["root"].(map[string]any)["children"] = []any{"title", "author"}
	document["frontmatter"] = map[string]any{"title": "Production of Z_c(3900)", "authors": []any{map[string]any{"name": "A. Author"}}}

	output, _ := renderTest(t, document)
	const titleText = "Production of $Z_c ( 3900 )$"
	const formatted = "#align(center, block(above: ltd-room, below: 20pt, text(size: 17pt, strong[" + titleText + "])))"
	beforeAuthors, authors, found := strings.Cut(output, "#align(center)[A. Author]")
	if !found || !strings.Contains(beforeAuthors, formatted) || strings.Count(output, "Production of ") != 1 || strings.Contains(output, "#align(center, grid(") {
		t.Errorf("want the formatted math title once, before the authors, got:\n%s", output)
	}
	_ = authors
}

// frontDocument: a title block, the author blocks the model printed, and the front matter.
func frontDocument(blocks []map[string]any, extra []map[string]any, front map[string]any) map[string]any {
	document := testDocument(nil, extra, nil)
	nodes := document["nodes"].(map[string]any)
	children := []any{}
	for _, node := range blocks {
		node["children"] = []any{}
		nodes[markup.JSONToS(node["id"])] = node
		children = append(children, node["id"])
	}
	nodes["root"].(map[string]any)["children"] = append(children, "section")
	document["frontmatter"] = front
	document["note_order"] = []any{}
	return document
}

func mathSpan(id string) map[string]any {
	return map[string]any{"type": "math", "node": id}
}

func markNode(id, value string) map[string]any {
	return map[string]any{"id": id, "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>` + value + `</mn></math>`}
}

// aa authors (papers4/1116): names with their superscript marks, affiliations once, numbered as
// LaTeX numbers them; a shared affiliation prints once.
func TestAuthorsCarryMarksAndAffiliationsOnce(t *testing.T) {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab, London"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"Engine Lab, London", "College, Cambridge"}, "emails": []any{}},
	}}
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), mathSpan("m1"), text(", Alan Turing"), mathSpan("m2"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine,
		paragraphOf("aff1", "1 Engine Lab, London"), paragraphOf("aff2", "2 College, Cambridge")}, []map[string]any{markNode("m1", "1"), markNode("m2", "1,2")}, authors)
	output, _ := renderTest(t, document)
	for _, want := range []string{`#align(center)[Ada Lovelace$""^(1)$, Alan Turing#super[$"1,2"$]]`,
		"#super[1] Engine Lab, London", "#super[2] College, Cambridge"} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q in:\n%s", want, output)
		}
	}
	if strings.Contains(output, "grid(") || strings.Count(output, "Engine Lab, London") != 1 {
		t.Errorf("affiliations must print once, with no grid:\n%s", output)
	}
}

// revtex authors (papers/0188): the corresponding author's email is a footnote on the author,
// and the standalone mail line in the first section prints nothing as body text.
func TestCorrespondingAuthorMailIsAFootnote(t *testing.T) {
	note := map[string]any{"id": "note1", "type": "note", "number": "*",
		"children": []any{"noteBody"}}
	noteBody := map[string]any{"id": "noteBody", "type": "paragraph", "content": []any{text("ada@example.org")}}
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{"ada@example.org"}},
	}}
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), map[string]any{"type": "note_reference", "target": "note1"},
	}}
	mailLine := map[string]any{"id": "mail", "type": "paragraph", "content": []any{
		map[string]any{"type": "symbol", "text": "*"}, text(" ada@example.org"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine},
		[]map[string]any{note, noteBody, mailLine}, authors)
	nodes := document["nodes"].(map[string]any)
	nodes["section"].(map[string]any)["children"] = []any{"mail"}
	document["note_order"] = []any{"note1"}
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "Ada Lovelace#footnote(numbering: _ => \"*\")[ada\\@example.org]") {
		t.Errorf("the note must sit on the author:\n%s", output)
	}
	if strings.Count(output, "@example.org") != 1 {
		t.Errorf("the address prints once, in the footnote, not as body text:\n%s", output)
	}
	if strings.Contains(output, "grid(") || strings.Contains(output, `\* ada`) {
		t.Errorf("no grid, no mail line:\n%s", output)
	}
}

// A running head's fields (papers/0136, papers4/1116): spans the model glued part with the
// space LaTeX prints between the fields.
func TestGluedRunningHeadFieldsPart(t *testing.T) {
	head := map[string]any{"id": "head", "type": "paragraph", "content": []any{
		text("manuscript no. a58990-26"), map[string]any{"type": "symbol", "text": "©"}, text("ESO 2026"),
	}}
	document := frontDocument([]map[string]any{head, paragraphOf("a", "A study of things.")}, nil,
		map[string]any{"title": "A Study of Things"})
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "manuscript no. a58990-26 © ESO 2026") {
		t.Errorf("running head fields must part:\n%s", output)
	}
}

// Spans parting a word are no fields: an initial in a font of its own (papers4/1095), and the text of an abstract
// (papers3/0781).
func TestStyledInitialStaysOnItsWord(t *testing.T) {
	spans := func(id, lead, initial string) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "content": []any{
			styledText(lead, "m", "n", 11), styledText(initial, "m", "it", 11), styledText("ubject", "m", "n", 11),
		}}
	}
	document := frontDocument([]map[string]any{spans("class", "", "S"), spans("a", "One ", "RES")}, nil,
		map[string]any{"title": "A Study of Things", "abstract_blocks": []any{"a"}})
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "#emph[S]ubject") || !strings.Contains(output, "One #emph[RES]ubject") {
		t.Errorf("a word is parted:\n%s", output)
	}
}

// Running text before the first section of a class without a profile is no title line (papers6/1230).
func TestEmphasizedLettersStayInTheirWordInOpeningText(t *testing.T) {
	paragraph := styledParagraphOf("a", styledText(strings.Repeat("We propose a method. ", 12)+"The q", "m", "n", 11),
		styledText("u", "b", "n", 11), styledText("ery method.", "m", "n", 11))
	output, _ := renderTest(t, frontDocument([]map[string]any{paragraph}, nil, map[string]any{}))
	if !strings.Contains(output, "The q#strong[u]ery method.") {
		t.Errorf("a word is parted:\n%s", output)
	}
}

func markMo(id, value string) map[string]any {
	return map[string]any{"id": id, "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>` + value + `</mo></math>`}
}

// IEEEtran shared affiliation list (papers5/1445): marks mid-block label the affiliations,
// the * before the first affiliation text is not the last author's second mark, and the
// printed "Email:" label groups the addresses under it.
func TestIEEEtranSharedAffiliationMarksAndEmailLabel(t *testing.T) {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"CoreLab, Istanbul"}, "emails": []any{"ada@x.org"}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"CoreLab, Istanbul", "Faculty, Ankara"}, "emails": []any{"alan@x.org"}},
		map[string]any{"name": "Grace Hopper", "affiliations": []any{"CoreLab, Istanbul"}, "emails": []any{}},
	}}
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), mathSpan("s1"), text(", Alan Turing"), mathSpan("s2"), text(", Grace Hopper"),
	}}
	affs := map[string]any{"id": "affs", "type": "paragraph", "content": []any{
		mathSpan("s3"), text(" CoreLab, Istanbul"), mathSpan("b1"), text(" Faculty, Ankara"),
		text(" Email: ada@x.org, alan@x.org"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), names, affs},
		[]map[string]any{markMo("s1", "∗"), markMo("s2", "∗"), markMo("s3", "∗"), markMo("b1", "•")}, authors)
	output, _ := renderTest(t, document)
	for _, want := range []string{`$""^(ast.op)$ CoreLab, Istanbul`, `$""^(bullet)$ Faculty, Ankara`,
		`Email: #link("mailto:ada@x.org")[ada\@x.org]`, `#link("mailto:alan@x.org")[alan\@x.org]`} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q to survive in:\n%s", want, output)
		}
	}
	// The last author's name carries no mark: the * before CoreLab labels the affiliation.
	if !strings.Contains(output, "Grace Hopper]") {
		t.Errorf("the affiliation * must not become the last author's mark:\n%s", output)
	}
	if strings.Count(output, "CoreLab, Istanbul") != 1 || strings.Count(output, "Email:") != 1 {
		t.Errorf("shared affiliations and the Email line print once each:\n%s", output)
	}
}

// Per-author affiliation blocks (papers3/0624): each author's own lines stand under their
// name, repeated lines repeated, never merged into one numbered shared list.
func TestPerAuthorAffiliationBlocksStayPerAuthor(t *testing.T) {
	brk := map[string]any{"type": "line_break"}
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"VRAR Lab, Darmstadt"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"Fraunhofer Inst, Darmstadt"}, "emails": []any{}},
		map[string]any{"name": "Grace Hopper", "affiliations": []any{"VRAR Lab, Darmstadt"}, "emails": []any{}},
	}}
	block := map[string]any{"id": "auth", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), brk, text("VRAR Lab, Darmstadt"), brk,
		text("Alan Turing"), brk, text("Fraunhofer Inst, Darmstadt"), brk,
		text("Grace Hopper"), brk, text("VRAR Lab, Darmstadt"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), block}, nil, authors)
	output, _ := renderTest(t, document)
	if strings.Count(output, "VRAR Lab, Darmstadt") != 2 || strings.Count(output, "Fraunhofer Inst, Darmstadt") != 1 {
		t.Errorf("each author keeps their own affiliation lines:\n%s", output)
	}
	for _, want := range []string{"Ada Lovelace", "Alan Turing", "Grace Hopper"} {
		if !strings.Contains(output, want) {
			t.Errorf("want author %q in:\n%s", want, output)
		}
	}
}

// IEEEtran with one \IEEEauthorblockA (papers4/0995): the marks pending from the last author
// ("1,3,†") are that author's, never the label of the "Equal contribution." note the block's
// own * precedes.
func TestAffiliationLabelIsNotThePendingAuthorMarks(t *testing.T) {
	brk := map[string]any{"type": "text", "text": " ", "line_break": true}
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Equal contribution.", "Southern University"}, "emails": []any{}},
		map[string]any{"name": "Feng Zheng", "affiliations": []any{"Corresponding author.", "Southern University", "Spatial AI"}, "emails": []any{}},
	}}
	block := map[string]any{"id": "auth", "type": "paragraph", "content": []any{
		text(" Ada Lovelace"), text("1,*"), text(", Feng Zheng"), text("1,3,"), text("†"), brk,
		text(" "), text("*"), text(" Equal contribution."), text(" †"), text(" Corresponding author."), brk,
		text(" 1"), text(" Southern University"), text(" 3"), text(" Spatial AI"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), block}, nil, authors)
	output, _ := renderTest(t, document)
	if strings.Contains(output, "1,3] Equal") || strings.Contains(output, "1,3,†] Equal") {
		t.Errorf("an author's pending marks must not label the note:\n%s", output)
	}
	if !strings.Contains(output, `#super[\*] Equal contribution.`) || !strings.Contains(output, `#super[†] Corresponding author.`) {
		t.Errorf("the notes carry their own marks:\n%s", output)
	}
}

// Per-author blocks stand side by side in a grid (papers3/0624, papers2/0408), up to four
// columns, each block its name, affiliation lines and e-mail under it. Four short blocks
// fit four columns when the page has room (papers3/0781).
func TestPerAuthorBlocksStandInAGrid(t *testing.T) {
	brk := map[string]any{"type": "line_break"}
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"VRAR Lab, Darmstadt"}, "emails": []any{"ada@x.org"}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"Fraunhofer Inst, Darmstadt"}, "emails": []any{}},
		map[string]any{"name": "Grace Hopper", "affiliations": []any{"VRAR Lab, Darmstadt"}, "emails": []any{}},
		map[string]any{"name": "Edsger Dijkstra", "affiliations": []any{"TU Dept, Eindhoven"}, "emails": []any{}},
	}}
	block := map[string]any{"id": "auth", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), brk, text("VRAR Lab, Darmstadt"), brk, text("ada@x.org"), brk,
		text("Alan Turing"), brk, text("Fraunhofer Inst, Darmstadt"), brk,
		text("Grace Hopper"), brk, text("VRAR Lab, Darmstadt"), brk,
		text("Edsger Dijkstra"), brk, text("TU Dept, Eindhoven"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), block}, nil, authors)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "#grid(columns: (1fr, 1fr, 1fr, 1fr), column-gutter: 0.5em, row-gutter: 1em, ") {
		t.Errorf("four per-author blocks must stand in a four-column grid:\n%s", output)
	}
	if strings.Contains(output, "#align(center)[Ada Lovelace \\ VRAR Lab, Darmstadt \\ #link") &&
		strings.Contains(output, "\n\n#align(center)[Alan Turing") {
		t.Errorf("per-author blocks must not stack full-width:\n%s", output)
	}
	for _, name := range []string{"Ada Lovelace", "Alan Turing", "Grace Hopper", "Edsger Dijkstra"} {
		if strings.Count(output, name) != 1 {
			t.Errorf("author %q must print once, in the grid:\n%s", name, output)
		}
	}
}

// perAuthorFixture: authors each with one affiliation line and (when non-empty) one e-mail,
// printed in that order in one author block, so the blocks are per-author.
func perAuthorFixture(names, affiliations, emails []string) map[string]any {
	brk := map[string]any{"type": "line_break"}
	authors := []any{}
	content := []any{}
	for index := range names {
		authors = append(authors, map[string]any{"name": names[index],
			"affiliations": []any{affiliations[index]}, "emails": []any{emails[index]}})
		content = append(content, text(names[index]), brk, text(affiliations[index]))
		if emails[index] != "" {
			content = append(content, brk, text(emails[index]))
		}
		if index+1 < len(names) {
			content = append(content, brk)
		}
	}
	front := map[string]any{"title": "A Study", "authors": authors}
	block := map[string]any{"id": "auth", "type": "paragraph", "content": content}
	return frontDocument([]map[string]any{paragraphOf("title", "A Study"), block}, nil, front)
}

// Long unbreakable e-mails are wider than a third of the text width: in three columns they
// overflow their cells and run together (papers/0169, where LaTeX lays 3+2+1), so the grid
// narrows to two columns, where each e-mail stands inside its cell.
func TestPerAuthorGridNarrowsForLongEmails(t *testing.T) {
	emails := []string{"a.verylongname.research@example.org", "b.otherlongname.research@example.org", "c.short@x.org"}
	document := perAuthorFixture(
		[]string{"Ada Lovelace", "Alan Turing", "Grace Hopper"},
		[]string{"Engine Lab, London", "Engine Lab, London", "College, Cambridge"}, emails)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "#grid(columns: (1fr, 1fr), column-gutter: 0.5em, row-gutter: 1em, ") {
		t.Errorf("long e-mails must narrow the grid to two columns:\n%s", output)
	}
	if strings.Contains(output, "#grid(columns: (1fr, 1fr, 1fr)") {
		t.Errorf("long e-mails must not stand in three columns:\n%s", output)
	}
	for _, email := range emails {
		if strings.Count(output, email) != 1 {
			t.Errorf("e-mail %q must print once, inside its cell:\n%s", email, output)
		}
	}
}

// Addresses too long for even two columns wrap to three lines or more in a narrow cell
// (papers/0226, revtex): the blocks stack full-width, as LaTeX stacks them.
func TestPerAuthorGridStacksForLongAddresses(t *testing.T) {
	long := "Laboratoire SPHYNX, Service de Physique, DSM, IRAMIS, CEA Saclay, CNRS URA 2464, 91191 Gif-sur-Yvette, France"
	document := perAuthorFixture(
		[]string{"Sergey Nazarenko", "Miguel Onorato", "Davide Proment"},
		[]string{long, long, "School of Mathematics, University of East Anglia, Norwich, United Kingdom"},
		[]string{"", "", ""})
	output, _ := renderTest(t, document)
	if strings.Contains(output, "#grid(") {
		t.Errorf("long addresses must not stand in a narrow-column grid:\n%s", output)
	}
	for _, name := range []string{"Sergey Nazarenko", "Miguel Onorato", "Davide Proment"} {
		if strings.Count(output, name) != 1 {
			t.Errorf("author %q must print once, stacked:\n%s", name, output)
		}
	}
	if strings.Count(output, "Laboratoire SPHYNX") != 2 {
		t.Errorf("each author's address must print under their name:\n%s", output)
	}
}

func orcidNode(id string) map[string]any {
	return map[string]any{"id": id, "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>[</mo><mn>0000</mn><mo>−</mo><mn>0003</mn><mo>−</mo><mn>1180</mn><mo>−</mo><mn>2159</mn><mo>]</mo></math>`}
}

// An ORCID iD in math after a name is a mark the model printed (llncs \orcidID,
// papers3/0812): it prints with the name's marks, once. A long math word is no mark: it prints
// as it stands, not raised.
func TestOrcidIDIsAnAuthorMark(t *testing.T) {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
	}}
	longWord := map[string]any{"id": "mword", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>abcdefghij</mi></math>`}
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), mathSpan("m1"), mathSpan("oid"), text(", Alan Turing"), mathSpan("mword"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), names,
		paragraphOf("aff", "Engine Lab")}, []map[string]any{markNode("m1", "1"), orcidNode("oid"), longWord}, authors)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, `Ada Lovelace$""^(1)$$""^([ 0000`) || !strings.Contains(output, "0000") || !strings.Contains(output, "2159") {
		t.Errorf("the ORCID iD must print as a mark of its author:\n%s", output)
	}
	if strings.Count(output, "0000") != 1 || !strings.Contains(output, `Alan Turing$"abcdefghij"$`) {
		t.Errorf("the iD prints once and a long math word is no mark:\n%s", output)
	}
}

// Numbered affiliation notes among the first section's paragraphs (\altaffiltext,
// papers/0220) print at the foot of the title page's matter, never between the halves of the
// sentence they split: the halves rejoin.
func TestAltaffilNotesLeaveTheBodyAndRejoinTheSentence(t *testing.T) {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab, London"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"College, Cambridge"}, "emails": []any{}},
	}}
	alta := map[string]any{"id": "alta", "type": "paragraph", "content": []any{
		text(" 1"), text(" Engine Lab, London; ada@x.org"), text(" 2"), text(" College, Cambridge"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("names", "Ada Lovelace, Alan Turing")},
		[]map[string]any{paragraphOf("prev", "We thank Ackermann "), alta,
			paragraphOf("next", "et al. for the data. More follows.")}, authors)
	document["nodes"].(map[string]any)["section"].(map[string]any)["children"] = []any{"prev", "alta", "next"}
	output, _ := renderTest(t, document)
	notes := "1 Engine Lab, London; ada\\@x.org \\ 2 College, Cambridge"
	if !strings.Contains(output, notes) {
		t.Errorf("the affiliation notes must print on the title page, numbered:\n%s", output)
	}
	if !strings.Contains(output, "We thank Ackermann et al. for the data. More follows.") {
		t.Errorf("the split sentence must rejoin:\n%s", output)
	}
	if strings.Count(output, "Engine Lab, London") != 1 || strings.Index(output, notes) > strings.Index(output, "We thank Ackermann") {
		t.Errorf("the notes print once, before the body, never inside it:\n%s", output)
	}
}

// A short front paragraph between the title and the author blocks (\IEEEspecialpapernotice,
// papers5/1445) prints there, not after the author block.
func TestFrontNoticeBetweenTitleAndAuthorsPrintsThere(t *testing.T) {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"),
		paragraphOf("notice", "(Invited Paper)"), paragraphOf("names", "Ada Lovelace, Alan Turing"),
		paragraphOf("aff", "Engine Lab")}, nil, authors)
	output, _ := renderTest(t, document)
	title := strings.Index(output, "A Study")
	notice := strings.Index(output, "(Invited Paper)")
	names := strings.Index(output, "Ada Lovelace")
	if notice < 0 || title > notice || notice > names || strings.Count(output, "(Invited Paper)") != 1 {
		t.Errorf("the notice must print once, between title and authors:\n%s", output)
	}
}

// A title-page author line the front matter names no author of (papers/0089: name, e-mail,
// address the model set back to back): the break LaTeX set after the e-mail is restored.
func TestEmailFieldInAnUnconsumedFrontLineStacks(t *testing.T) {
	line := map[string]any{"id": "auth", "type": "paragraph", "content": []any{
		boldText("Dana Ryder"), text(" dana.ryder@example.org"), italicText(" INRIA, France"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), line}, nil,
		map[string]any{"title": "A Study"})
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "dana.ryder\\@example.org \\ #emph[INRIA, France]") {
		t.Errorf("the address must stack under the name and e-mail line:\n%s", output)
	}
	if !strings.Contains(output, "#strong[Dana Ryder] dana.ryder\\@example.org") {
		t.Errorf("name and e-mail stay on their line, as LaTeX sets them:\n%s", output)
	}
}

// Short front paragraphs standing before the title blocks (AASTeX "Draft version" and
// "Typeset using LaTeX", papers4/0887; A&A manuscript headers, papers4/1116) print in order
// before the title, not after the author block (M28).
func TestPreTitleNoticesPrintBeforeTitle(t *testing.T) {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
	}}
	document := frontDocument([]map[string]any{
		paragraphOf("draft", "Draft version October 28, 2026"),
		paragraphOf("typeset", "Typeset using LaTeX manuscript style in AASTeX7"),
		paragraphOf("title", "A Study"),
		paragraphOf("names", "Ada Lovelace"),
		paragraphOf("aff", "Engine Lab"),
	}, nil, authors)
	for name, output := range map[string]string{
		"one-column": func() string { out, _ := renderTest(t, document); return out }(),
		"two-column": renderTwoColumn(t, document),
	} {
		draft := strings.Index(output, "Draft version October 28, 2026")
		typeset := strings.Index(output, "Typeset using LaTeX manuscript style in AASTeX7")
		title := strings.Index(output, "A Study")
		names := strings.Index(output, "Ada Lovelace")
		if draft < 0 || typeset < 0 || draft > typeset || typeset > title || title > names {
			t.Errorf("%s: want draft < typeset < title < authors (got %d, %d, %d, %d):\n%s",
				name, draft, typeset, title, names, output)
		}
		if strings.Count(output, "Draft version October 28, 2026") != 1 ||
			strings.Count(output, "Typeset using LaTeX manuscript style in AASTeX7") != 1 {
			t.Errorf("%s: pre-title notices must print once:\n%s", name, output)
		}
	}
}

// A pre-title notice prints before the title even when no author block is indexed;
// a paragraph over 40 words before the title stays out of preTitleNotices.
func TestPreTitleNoticeWithoutAuthorsAndLongParagraphLeftAlone(t *testing.T) {
	long := strings.Repeat("word ", 42)
	document := frontDocument([]map[string]any{
		paragraphOf("long", long),
		paragraphOf("draft", "Draft version October 28, 2026"),
		paragraphOf("title", "A Study"),
	}, nil, map[string]any{"title": "A Study"})
	output, _ := renderTest(t, document)
	draft := strings.Index(output, "Draft version October 28, 2026")
	title := strings.Index(output, "A Study")
	longAt := strings.Index(output, "word word word")
	if draft < 0 || draft > title || longAt < title {
		t.Errorf("want draft < title < long (got %d, %d, %d):\n%s", draft, title, longAt, output)
	}
}

// The authors under a supplement's own title, after the abstract, stay there: they are no second line of the author
// block (papers3/0786). Authors a class records only after the abstract are the author block all the same.
func TestAuthorsNamedAgainAfterTheAbstractStay(t *testing.T) {
	authors := map[string]any{"title": "A Study", "abstract_blocks": []any{"abstract"}, "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
		map[string]any{"name": "Carl Dahl", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
	}}
	title, names := paragraphOf("title", "A Study"), paragraphOf("names", "Ada Lovelace, Carl Dahl")
	abstract, body := paragraphOf("abstract", "We study engines."), paragraphOf("body", "Engines have been studied for long.")
	again := paragraphOf("again", "Ada Lovelace and Carl Dahl")
	output, _ := renderTest(t, frontDocument([]map[string]any{title, names, abstract, body, again}, nil, authors))
	if at := strings.Index(output, "Ada Lovelace and Carl Dahl"); at < strings.Index(output, "Engines have been") {
		t.Errorf("the supplement's authors left their place (at %d):\n%s", at, output)
	}
	output, _ = renderTest(t, frontDocument([]map[string]any{title, abstract, names, body}, nil, authors))
	if at := strings.Index(output, "Ada Lovelace"); at < 0 || at > strings.Index(output, "We study engines.") {
		t.Errorf("authors recorded after the abstract print before it (at %d):\n%s", at, output)
	}
}

// A document without sections (its headings are lines in a large font, papers5/1441) has a title page all the same,
// which ends where the running text begins: the short paragraphs after that are no lines of it.
func TestTitlePageOfADocumentWithoutSections(t *testing.T) {
	front := map[string]any{"title": "A Study", "abstract_blocks": []any{"abstract"}}
	document := frontDocument([]map[string]any{
		paragraphOf("title", "A Study"), paragraphOf("date", "Revised in May"), paragraphOf("abstract", "We study engines."), paragraphOf("keywords", "Keywords: engines"),
		paragraphOf("head", "1 The model"), paragraphOf("body", strings.Repeat("word ", 41)), paragraphOf("short", "Hence it turns."),
	}, nil, front)
	root := document["nodes"].(map[string]any)["root"].(map[string]any)
	blocks := root["children"].([]any)
	root["children"] = blocks[:len(blocks)-1] // the section
	output, _ := renderTest(t, document)
	for text, want := range map[string]int{"#align(center)[Revised": 0, "#align(center)[Keywords": 0, "#align(center)[1 The model": 0, "#align(center)[Hence": 0} {
		if got := strings.Count(output, text); got != want {
			t.Errorf("%q stands %d times, want %d:\n%s", text, got, want, output)
		}
	}
}
