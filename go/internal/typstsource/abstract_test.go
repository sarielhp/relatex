package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// abstractDocument: front blocks before the first section, the abstract's blocks named in the front matter.
func abstractDocument(front []map[string]any, abstract []any) map[string]any {
	document := testDocument([]map[string]any{styledParagraphOf("body", styledText(strings.Repeat("Body text at the base size. ", 20), "m", "n", 11))}, nil, nil)
	nodes := document["nodes"].(map[string]any)
	children := []any{}
	for _, node := range front {
		node["children"] = []any{}
		nodes[markup.JSONToS(node["id"])] = node
		children = append(children, node["id"])
	}
	nodes["root"].(map[string]any)["children"] = append(children, "section")
	document["frontmatter"] = map[string]any{"abstract_blocks": abstract}
	return document
}

func paragraphOf(id, value string) map[string]any {
	return map[string]any{"id": id, "type": "paragraph", "content": []any{text(value)}}
}

// An abstract whose first block is its "ABSTRACT" heading line (A&A, papers/0015): the line
// prints on its own (left, as recorded), then the body, inside one block.
func TestAbstractOpensAfterAConsumedHeadingLine(t *testing.T) {
	document := abstractDocument([]map[string]any{paragraphOf("h", " ABSTRACT"), paragraphOf("a", "Aims. We study.")}, []any{"h", "a"})
	output, _ := renderTest(t, document)
	if strings.Count(output, "#abstract") != 0 || strings.Count(output, "[") != strings.Count(output, "]") {
		t.Fatalf("unbalanced abstract:\n%s", output)
	}
	if !strings.Contains(output, "#block(width: 100%, inset: (x: 2em))[\nABSTRACT\n\nAims. We study.\n]") {
		t.Errorf("abstract not wrapped:\n%s", output)
	}
}

// An abstract whose class prints no title (its first block begins with the text, papers/0136's
// "Context." pattern): the template's heading is suppressed, the block wrapper prints the text.
func TestAbstractWithoutTitlePrintsNoHeading(t *testing.T) {
	document := abstractDocument([]map[string]any{paragraphOf("a", "Context. We study.")}, []any{"a"})
	output, _ := renderTest(t, document)
	if strings.Contains(output, "#abstract") || !strings.Contains(output, "#block(width: 100%, inset: (x: 2em))[\nContext. We study.\n]") {
		t.Errorf("abstract without a title must print no heading:\n%s", output)
	}
}

// An IEEEtran abstract (papers5/1185): the run-in word stands in the paragraph's first line,
// printed once with its punctuation, never as a centred heading of its own.
func TestAbstractRunInWordPrintsOnce(t *testing.T) {
	document := abstractDocument([]map[string]any{paragraphOf("a", "Abstract—We study.")}, []any{"a"})
	output, _ := renderTest(t, document)
	if strings.Count(output, "Abstract—") != 1 || strings.Contains(output, "#abstract") || !strings.Contains(output, "#block(width: 100%, inset: (x: 2em))[\nAbstract—We study.\n]") {
		t.Errorf("run-in abstract word must print once, in line:\n%s", output)
	}
}

// An abstract of two paragraphs, the first opening with its word: one block around both, the
// run-in word kept in the first paragraph.
func TestAbstractWrapsEveryBlock(t *testing.T) {
	document := abstractDocument([]map[string]any{paragraphOf("a", "Abstract. One."), paragraphOf("b", "Two.")}, []any{"a", "b"})
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "#block(width: 100%, inset: (x: 2em))[\nAbstract. One.\n\nTwo.\n]") {
		t.Errorf("abstract not wrapped:\n%s", output)
	}
}

// The abstract's last block stands in a list item (papers/0217's PACS line): the
// list renders it inline, so the abstract must close after the list — closing at
// the document end wrapped the whole body in the abstract block.
func TestAbstractClosesAfterAListItemBlock(t *testing.T) {
	document := testDocument([]map[string]any{
		{"id": "body", "type": "paragraph", "content": []any{text("Body text follows here and must stay outside the abstract block.")}},
	}, []map[string]any{
		{"id": "a", "type": "paragraph", "content": []any{text("Abstract. We discovered unusual behavior in the device.")}},
		{"id": "l", "type": "unordered_list", "children": []any{"i1"}},
		{"id": "i1", "type": "list_item", "children": []any{"b7"}},
		{"id": "b7", "type": "paragraph", "content": []any{text("PACS numbers: 05.70.JK")}},
	}, nil)
	nodes := document["nodes"].(map[string]any)
	nodes["root"].(map[string]any)["children"] = []any{"a", "l", "section"}
	document["frontmatter"] = map[string]any{"abstract_blocks": []any{"a", "b7"}}
	output, _ := renderTest(t, document)
	if strings.Count(output, "#block(width: 100%, inset: (x: 2em))[") != 1 {
		t.Errorf("abstract opened not exactly once:\n%s", output)
	}
	if want := "#list([PACS numbers: 05.70.JK])\n]\n\nBody text follows"; !strings.Contains(output, want) {
		t.Errorf("abstract must close after the list, before the body:\n%s", output)
	}
}

// styledText: a text span with a recorded series, shape and size (in pt).
func styledText(value, series, shape string, pt int64) map[string]any {
	style := map[string]any{"series": series, "shape": shape}
	if pt > 0 {
		style["size_sp"] = pt * 65536
	}
	return map[string]any{"type": "text", "text": value, "style": style}
}

func styledParagraphOf(id string, spans ...map[string]any) map[string]any {
	content := make([]any, len(spans))
	for index, span := range spans {
		content[index] = span
	}
	return map[string]any{"id": id, "type": "paragraph", "content": content}
}

// An IEEEtran journal abstract (papers2/0260): "Abstract" bold italic and the body bold, both
// at the recorded 9pt — the run-in word and the body keep those spans, no centred heading.
func TestAbstractRunInKeepsRecordedStylesAndSize(t *testing.T) {
	front := []map[string]any{styledParagraphOf("a",
		styledText("Abstract", "bx", "it", 9), styledText("—We study.", "bx", "n", 9))}
	document := abstractDocument(front, []any{"a"})
	output, _ := renderTest(t, document)
	if strings.Contains(output, "#abstract") || strings.Count(output, "Abstract") != 1 ||
		!strings.Contains(output, "#set text(size: 9pt)") ||
		!strings.Contains(output, "#strong[#emph[Abstract]]#strong[—We study.]") {
		t.Errorf("run-in abstract must keep its recorded styles and size, with no template heading:\n%s", output)
	}
}

// An amsart abstract (papers/0051): "Abstract." in small caps at 8pt, run-in, the body at 8pt.
func TestAbstractSmallCapsRunIn(t *testing.T) {
	front := []map[string]any{styledParagraphOf("a",
		styledText(" Abstract.", "m", "sc", 8), styledText(" For curves.", "m", "n", 8))}
	document := abstractDocument(front, []any{"a"})
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "#smallcaps[Abstract.]") || !strings.Contains(output, "#set text(size: 8pt)") || strings.Contains(output, "#abstract") {
		t.Errorf("small-caps run-in must print as recorded:\n%s", output)
	}
}

// A heading on its own line (an centred "ABSTRACT" of 12pt over a 9pt body, papers/0015's form
// with a class size): the line prints centred at its recorded size inside the abstract block.
func TestAbstractOwnLineHeadingRecordedSizeAndAlign(t *testing.T) {
	heading := styledParagraphOf("h", styledText("ABSTRACT", "bx", "n", 12))
	heading["align"] = "center"
	body := styledParagraphOf("a", styledText("Aims. We study.", "m", "n", 9))
	document := abstractDocument([]map[string]any{heading, body}, []any{"h", "a"})
	output, _ := renderTest(t, document)
	want := "#align(center)[#block[#set text(size: 12pt)\n#strong[ABSTRACT]]]\n\nAims. We study."
	if !strings.Contains(output, "#set text(size: 9pt)\n"+want) || strings.Contains(output, "#abstract") {
		t.Errorf("own-line heading must print centred at its recorded size:\n%s", output)
	}
}

// Front small print before the first numbered heading (acmart's "ACM Reference Format:" block,
// papers4/0958, at 8pt) keeps its recorded size; a body paragraph after the heading does not.
func TestFrontSmallPrintKeepsRecordedSize(t *testing.T) {
	top := []map[string]any{
		styledParagraphOf("acm", styledText("ACM Reference Format:", "bx", "n", 8)),
		styledParagraphOf("acmcite", styledText("Tokyo: ACM, 2026.", "m", "n", 8)),
		{"id": "intro", "type": "heading", "content": []any{text("1. Introduction")},
			"semantics": map[string]any{"kind": "heading", "level": 1, "printed_number": "1"}},
		styledParagraphOf("body", styledText(strings.Repeat("Body text. ", 20), "m", "n", 10)),
	}
	document := testDocument(top, nil, nil)
	document["block_order"] = []any{"acm", "acmcite", "intro", "body"}
	output, _ := renderTest(t, document)
	if strings.Count(output, "#set text(size: 8pt)") != 2 || strings.Contains(output, "#set text(size: 10pt)") {
		t.Errorf("front small print must keep its recorded size, body text must not be sized:\n%s", output)
	}
}

// A document whose whole body is 10pt: front paragraphs at 10pt are body-sized, so no #set.
func TestFrontParagraphAtBodySizeIsNotSized(t *testing.T) {
	front := []map[string]any{styledParagraphOf("a", styledText("Abstract. We study.", "m", "n", 10))}
	document := abstractDocument(front, []any{"a"})
	document["nodes"].(map[string]any)["body"] = styledParagraphOf("body",
		styledText(strings.Repeat("Body text at the base size. ", 20), "m", "n", 10))
	output, _ := renderTest(t, document)
	if strings.Contains(output, "#set text(size: 10pt)") {
		t.Errorf("body-sized front text must not get its own size rule:\n%s", output)
	}
}

// A footnote's paragraph (a title note at the recorded 7pt) takes no size rule of its own: Typst
// sets footnote text, and a block with a #set inside a title argument does not compile.
func TestFootnoteParagraphTakesNoFrontSmallPrint(t *testing.T) {
	call := styledParagraphOf("p", styledText(strings.Repeat("Body text at the base size. ", 20), "m", "n", 11),
		map[string]any{"type": "note_reference", "target": "b"})
	extra := []map[string]any{
		{"id": "b", "type": "note", "number": "1", "children": []any{"b-p"}},
		styledParagraphOf("b-p", styledText("A note in small print.", "m", "n", 7)),
	}
	document := testDocument([]map[string]any{call}, extra, nil)
	document["note_order"] = []any{"b"}
	document["block_order"] = []any{"b-p", "p"}
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "#footnote[") || strings.Contains(output, "set text(size: 7pt)") {
		t.Errorf("a footnote paragraph must not carry a size rule:\n%s", output)
	}
}

// A two-column paper whose abstract heading and paragraphs share a section (acmart before
// \maketitle, 20261216-abstract-double-place): the wrapper opens once before the heading and
// closes once after the last paragraph, never reopening at the section.
func TestTwoColumnHeadingFirstAbstractOpensAndClosesOnce(t *testing.T) {
	heading := map[string]any{"id": "h", "type": "heading", "content": []any{text("Abstract")},
		"semantics": map[string]any{"kind": "heading", "level": 1}}
	first := paragraphOf("a", "First abstract paragraph.")
	second := paragraphOf("b", "Second abstract paragraph.")
	body := paragraphOf("body", strings.Repeat("Body text at the base size. ", 20))
	document := testDocument([]map[string]any{heading, first, second, body}, nil, nil)
	document["frontmatter"] = map[string]any{"abstract_blocks": []any{"a", "b"}}
	doc := paperdoc.FromMap(document)
	e := hosted(core.DocFacts{Document: doc, Nodes: doc.Nodes, Directory: t.TempDir(), Root: testRoot}, &testWriter{})
	e.ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Columns: 2, Gutter: 12}
	indexDocument(e.ctx)
	output := render(e.ctx)
	open := "#place(top, float: true, scope: \"parent\")[#block(width: 100%, inset: (x: 2em))["
	if strings.Count(output, open) != 1 || strings.Count(output, "]]") != 1 {
		t.Fatalf("abstract wrapper opened %d, closed %d times:\n%s", strings.Count(output, open), strings.Count(output, "]]"), output)
	}
	openAt, closeAt := strings.Index(output, open), strings.Index(output, "]]")
	if openAt > strings.Index(output, "First abstract paragraph") || closeAt < strings.Index(output, "Second abstract paragraph") ||
		closeAt > strings.Index(output, "Body text") {
		t.Errorf("heading and paragraphs must stand inside the wrapper, body after it:\n%s", output)
	}
}

// The wrapper opens before its block renders (20261216-abstract-double-place), yet the first
// abstract block still drops a leading Abstract word when a consumed heading line prints the
// title, and a later block keeps a word of its own.
func TestAbstractWordDroppedOnceWhenTheWrapperOpensFirst(t *testing.T) {
	front := []map[string]any{paragraphOf("h", "Abstract"), paragraphOf("a", "Abstract. First abstract paragraph."),
		paragraphOf("b", "Abstract interpretation is the second paragraph.")}
	output, _ := renderTest(t, abstractDocument(front, []any{"a", "b"}))
	if strings.Contains(output, "Abstract. First") || !strings.Contains(output, "First abstract paragraph.") ||
		!strings.Contains(output, "Abstract interpretation is the second") {
		t.Errorf("the first block drops its Abstract word, the second keeps its own:\n%s", output)
	}
}
