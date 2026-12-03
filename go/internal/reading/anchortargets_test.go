package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/area/headings"
	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
)

// treeHeadingEvidence: an unnumbered chapter (context 3), a numbered section (context 5) and a run-in paragraph
// heading (context 7) whose title opens the second of its context's blocks, with their print tree entities; context 9
// is a heading the tree holds no title for.
func treeHeadingEvidence() *Evidence {
	chapter := textBlock("chapter", "section", int64(3), "Introduction")
	body := textBlock("body", "paragraph", int64(4), "Some text.")
	numbered := textBlock("numbered", "section", int64(5), "2 Methods")
	before := textBlock("before", "paragraph", int64(7), "Stray text.")
	runIn := textBlock("runin", "paragraph", int64(7), "Setup.", " The body.")
	runIn.TitleSpans, runIn.HasTitleSpans = 1, true
	untitled := textBlock("untitled", "section", int64(9), "3 Lost")
	entities := []printtree.Entity{
		{ID: 10, Type: "section", Class: printtree.ClassScope, Info: map[string]any{"counter": "chapter", "context": int64(3)}},
		{ID: 11, Type: "heading_title", Class: printtree.ClassBox, Info: map[string]any{"context": int64(3), "section": int64(10)}},
		{ID: 12, Type: "section", Class: printtree.ClassScope, Info: map[string]any{"counter": "section", "context": int64(5)}},
		{ID: 13, Type: "heading_title", Class: printtree.ClassBox, Info: map[string]any{"context": int64(5), "section": int64(12)}},
		{ID: 14, Type: "section", Class: printtree.ClassScope, Info: map[string]any{"counter": "paragraph", "context": int64(7), "runin": true}},
		{ID: 15, Type: "heading_title", Class: printtree.ClassBox, Info: map[string]any{"context": int64(7), "section": int64(14)}},
	}
	records := factStream("heading_number",
		map[string]any{"entity": int64(5), "printed": printedField("2")},
		map[string]any{"entity": int64(3), "printed": map[string]any{"unobserved": "unnumbered"}},
	)
	e := testEvidence(records, []*Block{chapter, body, numbered, before, runIn, untitled})
	e.headingTree = headings.New(entities)
	return e
}

// A label names the heading TeX recorded (tree_heading) when the tree holds its title: a displayed heading's block,
// a run-in heading's titled block; none for a heading without a title, a formula's label or no recorded heading.
func TestTreeHeadingBlocks(t *testing.T) {
	for _, test := range []struct {
		name  string
		label *LabelRecord
		want  []string
	}{
		{"numbered", &LabelRecord{Name: "a", Counter: "section", Number: "2", TreeHeading: 5, HasTreeHeading: true}, []string{"numbered"}},
		{"starred", &LabelRecord{Name: "b", Counter: "chapter", Number: "", TreeHeading: 3, HasTreeHeading: true}, []string{"chapter"}},
		{"run in", &LabelRecord{Name: "d", Counter: "section", Number: "2", TreeHeading: 7, HasTreeHeading: true}, []string{"runin"}},
		{"no title", &LabelRecord{Name: "g", Counter: "section", Number: "3", TreeHeading: 9, HasTreeHeading: true}, nil},
		{"no heading", &LabelRecord{Name: "e", Counter: "table", Number: "1"}, nil},
		{"formula", &LabelRecord{Name: "f", Counter: "equation", Formula: int64(2), TreeHeading: 5, HasTreeHeading: true}, nil},
	} {
		e := treeHeadingEvidence()
		got := e.treeHeadingBlocks(test.label)
		if len(got) != len(test.want) || len(got) == 1 && blockIDs(got)[0] != test.want[0] {
			t.Errorf("%s: %v, want %v", test.name, blockIDs(got), test.want)
		}
	}
	e := treeHeadingEvidence()
	e.treeHeadingBlocks(&LabelRecord{Name: "b", Counter: "chapter", TreeHeading: 3, HasTreeHeading: true})
	e.treeHeadingBlocks(&LabelRecord{Name: "a", Counter: "section", Number: "2", TreeHeading: 5, HasTreeHeading: true})
	if !e.starredTitles["b"] || e.starredTitles["a"] {
		t.Errorf("unnumbered headings' labels: %v, want only b", e.starredTitles)
	}
}

// Without a print tree the sectioning labels are declared once (heading.untreed); with one, nothing is declared.
func TestUntreedHeadingsDeclared(t *testing.T) {
	records := []map[string]any{
		{"kind": "label", "name": "s", "counter": "section", "number": "1"},
		{"kind": "label", "name": "t", "counter": "table", "number": "1"},
		{"kind": "label", "name": "u", "counter": "subsection", "number": "1.1"},
	}
	e := testEvidence(records, nil)
	e.headingTree = areas.NoHeadings{}
	e.declareUntreedHeadings()
	if len(e.diagnostics) != 1 || e.diagnostics[0].Code != "heading_membership_untreed" || e.diagnostics[0].Labels != 2 {
		t.Errorf("untreed: %v", e.diagnostics)
	}
	e = treeHeadingEvidence()
	e.input = testInput(records)
	e.declareUntreedHeadings()
	if len(e.diagnostics) != 0 {
		t.Errorf("treed: %v", e.diagnostics)
	}
}

func TestNamedLinksUseTheVerifiedPhantomSectionTable(t *testing.T) {
	for _, tc := range []struct {
		name       string
		cellBlocks int
		want       string
	}{
		{"shipped once", 1, "notation"},
		{"never shipped", 0, ""},
		{"ambiguous placement", 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, printed, formula := phantomTableEvidence(tc.cellBlocks)
			requireReadingSuccess(t, e.resolveTargets())
			e.resolveReferences()
			if got := toS(printed.TargetBlock); printed.HasTargetBlock != (tc.want != "") || printed.HasTargetBlock && got != tc.want {
				t.Errorf("reference target %v, want %q", printed.TargetBlock, tc.want)
			}
			if tc.want != "" {
				if formula.Link == nil || formula.Link.TargetBlock != tc.want || len(e.diagnostics) != 0 {
					t.Fatalf("formula link %+v, diagnostics %v", formula.Link, e.diagnostics)
				}
				return
			}
			alerts := 0
			for _, row := range e.diagnostics {
				if row.Code == "unresolved_reference_use" && row.Target == "notation:p" {
					alerts++
				}
			}
			if alerts != 2 || formula.Link != nil {
				t.Fatalf("want one unresolved alert per printed use, got %d and formula link %+v", alerts, formula.Link)
			}
		})
	}
}

func TestMathLinksFollowTheirProjectedTable(t *testing.T) {
	e, _, formula := phantomTableEvidence(1)
	requireReadingSuccess(t, e.resolveTargets())
	e.resolveReferences()
	e.relocateMathLinks(map[any]any{"notation": "grid"})
	piece := e.mathReferences[0].Content[0]
	if formula.Link == nil || formula.Link.TargetBlock != "grid" || piece.TargetBlock != "grid" {
		t.Fatalf("after projection, formula link %+v and math reference target %v", formula.Link, piece.TargetBlock)
	}
}

func phantomTableEvidence(cellBlocks int) (*Evidence, *Span, *Span) {
	e := treeHeadingEvidence()
	e.input.TableAnchors = []TableAnchor{{Label: "notation:p", Anchor: "section*.5", Table: 4, Page: 6}}
	printed := &Span{Type: "reference", ID: "r1", Reference: int64(1), Target: "notation:p", Text: "optimal polygon"}
	math := &Span{Type: "math", Occurrence: "m1"}
	inner := &Span{Type: "reference", ID: "r2", Reference: int64(2), Target: "notation:p", Text: "P"}
	e.blocks = append(e.blocks, &Block{ID: "use", Content: []*Span{printed, math}})
	for _, sp := range []*Span{printed, inner} {
		ref := &ReferenceRecord{Reference: sp.Reference, Target: sp.Target, Selector: `\hyperref`}
		e.input.References = append(e.input.References, ref)
		e.references.Set(sp.Reference, ref)
	}
	e.mathReferences = []*MathReferenceEntry{{Occurrence: "m1", Content: []*Span{inner}}}
	e.enclosingLinks = map[any]enclosingLink{"m1": {reference: inner.Reference, span: math}}
	for _, id := range []string{"notation", "duplicate"}[:cellBlocks] {
		block := textBlock(id, "paragraph", int64(8), "Optimal polygon")
		block.Pages = []any{int64(6)}
		e.origins[block.Content[0]] = &SpanOrigin{HasTable: true, Table: int64(4)}
		e.blocks = append(e.blocks, block)
	}
	return e, printed, math
}
