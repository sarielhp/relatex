package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestListItemHangingLabelsAndSpaces(t *testing.T) {
	bold := &paperdoc.Style{
		Source: new("nfss-font-id"), FontID: new(int64(2)), FontName: new("cmbx10"),
		Encoding: new("OT1"), Family: new("cmr"), Series: new("bx"), Shape: new("n"),
		Generic: new("serif"), SizeSP: new(int64(655360)),
	}
	doc := &paperdoc.Document{
		Root:      "root",
		Citations: map[string]any{"entries": []any{}, "links": []any{}, "calls": []any{}},
		Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"ul1", "ol1", "dl1"}},
			"ul1":  {ID: "ul1", Type: "unordered_list", Children: []string{"li1", "li2", "li3"}},
			"li1":  {ID: "li1", Type: "list_item", Children: []string{"p1", "p1b"}},
			"p1":   {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("• First line wraps.")}}},
			"p1b":  {ID: "p1b", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("Second paragraph.")}}},
			"li2":  {ID: "li2", Type: "list_item", Children: []string{"p2"}},
			"p2": {ID: "p2", Type: "paragraph", Content: []*paperdoc.Span{
				{Type: "math", Node: new("m1")},
				{Type: "text", Text: new(" ")},
				{Type: "text", Text: new("Math bullet item.")},
			}},
			"m1": {ID: "m1", Type: "math", MathML: new(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>•</mo></math>`)},
			// Beamer drawn marker item must not split its text.
			"li3": {ID: "li3", Type: "list_item", Marker: &paperdoc.Marker{Shape: "square"}, Children: []string{"p3"}},
			"p3":  {ID: "p3", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("1. Drawn marker keeps text.")}}},
			// Wide labels in ordered_list.
			"ol1": {ID: "ol1", Type: "ordered_list", Children: []string{"li4", "li5"}},
			"li4": {ID: "li4", Type: "list_item", Children: []string{"p4"}},
			"p4":  {ID: "p4", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("(viii) Roman numeral.")}}},
			"li5": {ID: "li5", Type: "list_item", Children: []string{"p5"}},
			"p5":  {ID: "p5", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("[Step 12] Bracket label with space.")}}},
			// Description list with bold term.
			"dl1": {ID: "dl1", Type: "description_list", Children: []string{"li6"}},
			"li6": {ID: "li6", Type: "list_item", Children: []string{"p6"}},
			"p6": {ID: "p6", Type: "paragraph", Content: []*paperdoc.Span{
				{Type: "text", Text: new("Assumption 1:"), Style: bold},
				{Type: "text", Text: new(" Details follow.")},
			}},
		},
	}
	page := (&Paper{doc: doc, bullets: bulletLabels(doc), base: 655360}).Render()
	for _, want := range []string{
		`ul.unordered_list, ol.ordered_list { padding-inline-start: 2.5rem; }`,
		`[data-list-label] { display: inline-block; min-width: 2rem; text-align: right; margin-inline-start: -2.5rem; margin-inline-end: .5rem;`,
		`[data-math-bullet], li > p:first-of-type > [data-kind="math"]:first-child:has(> [aria-hidden="true"]) { vertical-align: middle; line-height: 0; }`,
		`<span data-list-label="list" data-kind="text">•</span><span data-list-space data-join-cont data-kind="text"> </span><span data-join-cont data-kind="text">First line wraps.</span>`,
		`<span data-list-label="list" data-math-bullet data-kind="math"><math`,
		`<span data-list-space data-kind="text"> </span><span data-kind="text">Math bullet item.</span>`,
		`<li id="li3" data-structure="list_item" class="list_item" style="list-style-type:square"><p id="p3" data-block="paragraph" class="paragraph"><span data-kind="text">1. Drawn marker keeps text.</span></p></li>`,
		`<span data-list-label="list" data-kind="text">(viii)</span><span data-list-space data-join-cont data-kind="text"> </span><span data-join-cont data-kind="text">Roman numeral.</span>`,
		`<span data-list-label="list" data-kind="text">[Step 12]</span><span data-list-space data-join-cont data-kind="text"> </span><span data-join-cont data-kind="text">Bracket label with space.</span>`,
		`data-list-label="desc" data-kind="text">Assumption 1:</span></dt><dd class="description-body"><p id="p6" data-block="paragraph" class="paragraph"><span data-list-space data-kind="text"> </span><span data-join-cont data-kind="text">Details follow.</span>`,
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("rendered page missing %q:\n%s", want, page)
		}
	}
}

func TestBibliographyListLabelsHang(t *testing.T) {
	entry := int64(1)
	entry2 := int64(2)
	doc := &paperdoc.Document{
		Root:      "root",
		Citations: map[string]any{"entries": []any{}, "links": []any{}, "calls": []any{}},
		Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"s1"}},
			"s1":   {ID: "s1", Type: "section", Children: []string{"h1", "e1", "e2"}},
			"h1":   {ID: "h1", Type: "heading", Content: []*paperdoc.Span{{Type: "text", Text: new("References")}}},
			"e1":   {ID: "e1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("[12] A. Author."), BibliographyEntry: &entry}}},
			"e2":   {ID: "e2", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("[Gup00]"), BibliographyEntry: &entry2}, {Type: "text", Text: new(" B. Author."), BibliographyEntry: &entry2}}},
		},
	}
	page := (&Paper{doc: doc, labelsNamed: true}).Render()
	for _, want := range []string{
		`<div role="listitem"><p id="e1" data-block="paragraph" class="paragraph"><span data-bibliography-entry="1" data-list-label="bib" data-kind="text">[12]</span><span data-bibliography-entry="1" data-list-space data-join-cont data-kind="text"> </span><span data-bibliography-entry="1" data-join-cont data-kind="text">A. Author.</span></p></div>`,
		`<div role="listitem"><p id="e2" data-block="paragraph" class="paragraph"><span data-bibliography-entry="2" data-list-label="bib" data-kind="text">[Gup00]</span><span data-bibliography-entry="2" data-list-space data-kind="text"> </span><span data-bibliography-entry="2" data-join-cont data-kind="text">B. Author.</span></p></div>`,
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("bibliography page missing %q:\n%s", want, page)
		}
	}
}

func TestALabelWithAFormulaEndsAtItsBracket(t *testing.T) {
	entry, plus := int64(2), "m"
	text := func(value string) *paperdoc.Span {
		return &paperdoc.Span{Type: "text", Text: &value, BibliographyEntry: &entry}
	}
	paper := &Paper{doc: &paperdoc.Document{Nodes: map[string]*paperdoc.Node{}}}
	spans := paper.endLabelSpan([]*paperdoc.Span{text("[ABB"), {Type: "math", Node: &plus}, text("05] S. Arkhipov")})
	if len(spans) != 4 || *spans[2].Text != "05]" || *spans[3].Text != " S. Arkhipov" {
		t.Errorf("%d pieces", len(spans))
	}
}
