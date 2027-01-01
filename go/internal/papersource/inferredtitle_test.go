package papersource

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

const smallType, largeType = int64(655360), int64(943718) // 10 pt and 14.4 pt

func setText(size int64, font, text string) map[string]any {
	return map[string]any{"type": "text", "text": text, "style": map[string]any{"size_sp": size, "font_name": font}}
}

func setBlock(kind string, spans ...map[string]any) map[string]any {
	content := make([]any, len(spans))
	for index, span := range spans {
		content[index] = span
	}
	return map[string]any{"type": kind, "content": content}
}

// handSet is a document of the blocks, b0 first, and a long paragraph in small type at its end.
func handSet(blocks ...map[string]any) *paperdoc.Document {
	blocks = append(blocks, setBlock("paragraph", setText(smallType, "R", strings.Repeat("The text of the paper goes on. ", 20))))
	nodes, order := map[string]any{}, []any{}
	for index, value := range blocks {
		id := "b" + string(rune('0'+index))
		value["id"] = id
		nodes[id], order = value, append(order, id)
	}
	nodes["root"] = map[string]any{"id": "root", "type": "document", "children": order}
	return paperdoc.FromMap(map[string]any{"root": "root", "nodes": nodes, "main_block_order": order, "block_order": order,
		"identity": map[string]any{"input_sha256": "abc"}})
}

// boldLine is a paragraph in bold type of the size of the text.
func boldLine(align, text string) map[string]any {
	span := setText(smallType, "B", text)
	span["style"].(map[string]any)["series"] = "bx"
	block := setBlock("paragraph", span)
	block["align"] = align
	return block
}

func lines(texts ...string) map[string]any {
	spans := []map[string]any{}
	for index, text := range texts {
		if index > 0 {
			spans = append(spans, map[string]any{"type": "text", "text": " ", "line_break": true})
		}
		spans = append(spans, setText(smallType, "R", text))
	}
	return setBlock("paragraph", spans...)
}

func atRight(text string) map[string]any {
	block := setBlock("paragraph", setText(smallType, "R", text))
	block["align"] = "right"
	return block
}

func largeRight(text string) map[string]any {
	block := largeLine(text)
	block["align"] = "right"
	return block
}

func anywhere(*paperdoc.Node) bool { return true }

func largeLine(text string) map[string]any {
	return setBlock("paragraph", setText(largeType, "B", text))
}

func TestTheFirstLargeParagraphIsTheTitle(t *testing.T) {
	author := func() map[string]any { return setBlock("paragraph", setText(smallType, "R", "Ada Lovelace")) }
	picture := setBlock("paragraph", map[string]any{"type": "image", "asset": "logo.pdf"})
	for name, test := range map[string]struct {
		blocks []map[string]any
		want   []string
	}{
		"alone":              {[]map[string]any{largeLine("Paths under catastrophes"), author()}, []string{"b0"}},
		"a picture above":    {[]map[string]any{picture, largeLine("Paths under catastrophes"), author()}, []string{"b1"}},
		"two lines":          {[]map[string]any{largeLine("Paths under"), largeLine("catastrophes"), author()}, []string{"b0", "b1"}},
		"a smaller line":     {[]map[string]any{largeLine("Paths under catastrophes"), setBlock("paragraph", setText(smallType+100000, "B", "A glimpse"))}, []string{"b0"}},
		"text above":         {[]map[string]any{author(), largeLine("Paths under catastrophes")}, nil},
		"a number above":     {[]map[string]any{atRight("CPHT-RR097"), atRight("May 1995"), largeLine("Paths under catastrophes"), author()}, []string{"b2"}},
		"numbers at left":    {[]map[string]any{lines("CERN-TH/95-76", "DFPD 95/TH/18"), largeLine("Paths under catastrophes"), author()}, []string{"b1"}},
		"a name among them":  {[]map[string]any{lines("CERN-TH/95-76", "Ada Lovelace"), largeLine("Paths under catastrophes"), author()}, nil},
		"a sentence over it": {[]map[string]any{lines("This is a sentence with 5 or more words"), largeLine("Paths under catastrophes"), author()}, nil},
		"a number, bold":     {[]map[string]any{atRight("CPHT-RR097"), boldLine("center", "Paths under many catastrophes"), author()}, nil},
		"a large line right": {[]map[string]any{largeRight("A large line at the right"), author()}, []string{"b0"}},
		"a heading above":    {[]map[string]any{setBlock("heading", setText(largeType, "B", "Introduction")), largeLine("Paths under catastrophes")}, nil},
		"of the text":        {[]map[string]any{setBlock("paragraph", setText(smallType, "B", "Paths under catastrophes")), author()}, nil},
		"\\large":            {[]map[string]any{setBlock("paragraph", setText(smallType*12/10, "B", "Paths under catastrophes")), author()}, nil},
		"two sizes":          {[]map[string]any{setBlock("paragraph", setText(largeType, "B", "Paths under"), setText(largeType+70000, "B", "it all")), author()}, nil},
		"a part":             {[]map[string]any{largeLine("Table of Contents"), author()}, nil},
		"a chapter":          {[]map[string]any{largeLine("Chapter 1"), author()}, nil},
		"a sentence":         {[]map[string]any{largeLine("This paper is withdrawn."), author()}, nil},
		"a mark":             {[]map[string]any{largeLine("DRAFT 2"), author()}, nil},
		"a long text":        {[]map[string]any{largeLine(strings.Repeat("large words ", 40)), author()}, nil},
		"an author as big":   {[]map[string]any{largeLine("Paths under catastrophes"), setBlock("paragraph", setText(largeType, "R", "Ada Lovelace"))}, nil},
		"bold, centred":      {[]map[string]any{boldLine("center", "Paths under"), boldLine("center", "many catastrophes"), author()}, []string{"b0", "b1"}},
		"bold, not centred":  {[]map[string]any{boldLine("left", "Paths under many catastrophes"), author()}, nil},
		"bold text behind":   {[]map[string]any{boldLine("center", "Paths under many catastrophes"), boldLine("left", "Ada Lovelace"), author()}, nil},
		"bold, larger below": {[]map[string]any{boldLine("center", "Studies of Paths and Graphs"), author(), largeLine("Paths")}, nil},
		"bold, an author":    {[]map[string]any{boldLine("center", "Ada B. Lovelace"), author()}, nil},
		"bold, a draft":      {[]map[string]any{boldLine("center", "Preliminary draft: paths under catastrophes"), author()}, nil},
		"bold, a journal":    {[]map[string]any{boldLine("center", "The Journal of Applied Results"), author()}, nil},
		"bold, a letterhead": {[]map[string]any{boldLine("center", "University of Somewhere, Department of Mathematics"), author()}, nil},
		"bold, an exercise":  {[]map[string]any{boldLine("center", "Exercise 1: paths under catastrophes"), author()}, nil},
		"a larger one next":  {[]map[string]any{largeLine("Journal of Paths"), author(), setBlock("paragraph", setText(largeType*2, "B", "Paths"))}, nil},
	} {
		if got := titleSetByHand(handSet(test.blocks...), anywhere); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

func TestATitleSetByHandStandsOnTheFirstPageOfAPaper(t *testing.T) {
	document := handSet(largeLine("Paths under catastrophes"))
	if got := titleSetByHand(document, func(*paperdoc.Node) bool { return false }); got != nil {
		t.Errorf("a title on a later page: %v", got)
	}
	deck := true
	document.PageGeometry = &paperdoc.PageGeometry{Beamer: &deck}
	if got := titleSetByHand(document, anywhere); got != nil {
		t.Errorf("the title of a deck: %v", got)
	}
}

// inferred runs the step on a document whose blocks all stand on the first page.
func inferred(document *paperdoc.Document, stream *StreamInspection, declared string) (bool, *diagnostics.Diagnostics) {
	codes := map[string]any{"codes": map[string]any{"title.inferred": map[string]any{"level": "warning"}}}
	collected := diagnostics.New(codes, nil, false)
	s := &Source{main: "main.tex", declaredTitle: declared, diagnostics: collected, blockPages: map[string]int64{}}
	for _, node := range document.Nodes {
		s.blockPages[nodeInspectionKey(node)] = 1
	}
	return s.inferTitle(stream, document), collected
}

func TestAnInferredTitleIsRecordedAndDeclared(t *testing.T) {
	document := handSet(largeLine("Paths under"), largeLine("catastrophes∗"))
	done, collected := inferred(document, &StreamInspection{}, "")
	if !done || document.Frontmatter == nil {
		t.Fatal("no title was inferred")
	}
	front := document.Map()["frontmatter"].(map[string]any)
	if front["title"] != "Paths under catastrophes" || front["title_inferred"] != true || len(document.Frontmatter.TitleBlocks) != 2 {
		t.Errorf("front matter %v", front)
	}
	if got := len(collected.Entries()); got != 1 {
		t.Errorf("%d diagnostics", got)
	}
}

func TestTheTitleOfTeXsRoleIsNeverInferred(t *testing.T) {
	document := handSet(largeLine("Paths under catastrophes"))
	if done, _ := inferred(document, &StreamInspection{}, "Paths"); done || document.Frontmatter != nil {
		t.Error("a title is inferred beside a declared one")
	}
	role := &StreamInspection{RoleTitle: []*reading.DiagnosticRecord{{Spans: make([]reading.RoleSpan, 1)}}}
	if done, _ := inferred(document, role, ""); done || document.Frontmatter != nil {
		t.Error("a title is inferred beside the text of the title role")
	}
}

// The rule a title page prints under its title is no part of the name and ends it (books/0005).
func TestARuleUnderATitleSetByHand(t *testing.T) {
	const pt = int64(65536)
	rule := map[string]any{"type": "rule", "width_sp": 345 * pt, "height_sp": pt, "depth_sp": 4 * pt}
	title := largeLine("Notes on Things")
	title["content"] = append(title["content"].([]any), rule)
	document := handSet(title, largeLine("Another Large Line"), lines("Words of the text that goes on in the common size of the document."))
	if blocks := titleSetByHand(document, anywhere); len(blocks) != 0 {
		t.Errorf("a line as large behind the rule: %v", blocks)
	}
	document = handSet(title, lines("Words of the text that goes on in the common size of the document."))
	if blocks := titleSetByHand(document, anywhere); len(blocks) != 1 {
		t.Errorf("blocks %v", blocks)
	}
	if found, _ := inferred(document, &StreamInspection{}, ""); !found || document.Frontmatter.Title != "Notes on Things" {
		t.Errorf("title %v", document.Frontmatter)
	}
	rule["margin_right_sp"] = -40 * pt // wider than its line: the independent check does not take it for the title's
	document = handSet(title, lines("Words of the text that goes on in the common size of the document."))
	if blocks := titleSetByHand(document, anywhere); len(blocks) != 0 {
		t.Errorf("a rule with margins: %v", blocks)
	}
}
