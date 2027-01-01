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
	appendix := textBlock("appendix", "section", int64(11), "Appendix C Equations")
	entities := []printtree.Entity{
		{ID: 10, Type: "section", Class: printtree.ClassScope, Info: map[string]any{"counter": "chapter", "context": int64(3)}},
		{ID: 11, Type: "heading_title", Class: printtree.ClassBox, Info: map[string]any{"context": int64(3), "section": int64(10)}},
		{ID: 12, Type: "section", Class: printtree.ClassScope, Info: map[string]any{"counter": "section", "context": int64(5)}},
		{ID: 13, Type: "heading_title", Class: printtree.ClassBox, Info: map[string]any{"context": int64(5), "section": int64(12)}},
		{ID: 14, Type: "section", Class: printtree.ClassScope, Info: map[string]any{"counter": "paragraph", "context": int64(7), "runin": true}},
		{ID: 15, Type: "heading_title", Class: printtree.ClassBox, Info: map[string]any{"context": int64(7), "section": int64(14)}},
		{ID: 16, Type: "section", Class: printtree.ClassScope, Info: map[string]any{"counter": "section", "context": int64(11)}},
		{ID: 17, Type: "heading_title", Class: printtree.ClassBox, Info: map[string]any{"context": int64(11), "section": int64(16)}},
	}
	records := factStream("heading_number",
		map[string]any{"entity": int64(5), "printed": printedField("2")},
		map[string]any{"entity": int64(3), "printed": map[string]any{"unobserved": "unnumbered"}},
		map[string]any{"entity": int64(11), "printed": printedField("Appendix C")},
	)
	e := testEvidence(records, []*Block{chapter, body, numbered, before, runIn, untitled, appendix})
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
		{"numbered heading, starred anchor with no evidence against ownership", &LabelRecord{Name: "a2", Counter: "section", Number: "2", Anchor: "section*.9", TreeHeading: 5, HasTreeHeading: true}, []string{"numbered"}},
		{"word-numbered appendix heading owns its starred anchor", &LabelRecord{Name: "app", Counter: "section", Number: "C", Anchor: "section*.7", TreeHeading: 11, HasTreeHeading: true}, []string{"appendix"}},
		{"numbered heading, equation anchor", &LabelRecord{Name: "a3", Counter: "section", Number: "2", Anchor: "equation.24", TreeHeading: 5, HasTreeHeading: true}, nil},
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
	// A plain-numbered heading with no earlier non-starred label of its own and no later
	// enclosing heading (`Appendix C`'s `4.`, revtex's `B.`) owns its starred anchor.
	e = treeHeadingEvidence()
	if got := e.treeHeadingBlocks(&LabelRecord{Name: "sub", Counter: "section", Number: "2", Anchor: "section*.9", TreeHeading: 5, HasTreeHeading: true}); len(got) != 1 || blockIDs(got)[0] != "numbered" {
		t.Errorf("appendix subsection: %v, want [numbered]", blockIDs(got))
	}
	// The same heading with an earlier label of its own on a non-starred anchor (`subsection.2`)
	// does not own a later starred anchor (a `\phantomsection` in its paragraph).
	e.input.Labels = append(e.input.Labels, &LabelRecord{Name: "a", Counter: "section", Number: "2", Anchor: "subsection.2", TreeHeading: 5, HasTreeHeading: true, Seq: int64(1)})
	if got := e.treeHeadingBlocks(&LabelRecord{Name: "y", Counter: "section", Number: "2", Anchor: "section*.9", TargetEntity: int64(5), TreeHeading: 5, HasTreeHeading: true, Seq: int64(9)}); got != nil {
		t.Errorf("phantomsection after own label: %v, want nil", blockIDs(got))
	}
	// Nor when the label runs under a later heading of its own counter (its target entity is
	// one): a starred heading intervened since the tree heading set the counter.
	e = treeHeadingEvidence()
	e.input.HeadingContexts = append(e.input.HeadingContexts,
		HeadingContextRecord{Seq: int64(10), Entity: int64(5), Counter: "section"},
		HeadingContextRecord{Seq: int64(50), Entity: int64(7), Counter: "section"})
	if got := e.treeHeadingBlocks(&LabelRecord{Name: "y", Counter: "section", Number: "2", Anchor: "section*.9", TargetEntity: int64(7), TreeHeading: 5, HasTreeHeading: true, Seq: int64(9)}); got != nil {
		t.Errorf("label under intervening heading: %v, want nil", blockIDs(got))
	}
}

// A label whose anchor was set after the numbered heading its counter and number carry (a bare
// `\phantomsection`, section*.2; a float label on the last equation's anchor, equation.24 with a
// stale subsection number) names the anchor's own block: the paragraph holding the phantomsection
// point, the display tagged with the anchor's number. The printed number stays the heading's.
func TestForeignAnchorBlocksOwnPlace(t *testing.T) {
	e := treeHeadingEvidence()
	e.blocks = append(e.blocks,
		textBlock("phantom", "paragraph", int64(6), "Phantom text here."),
		textBlock("eq9", "display_math", int64(44), "a = b", "(9)"),
		textBlock("eq24", "display_math", int64(43), "x = y", "(24)"))
	for _, test := range []struct {
		name  string
		label *LabelRecord
		want  []string
	}{
		{"phantomsection", &LabelRecord{Name: "y", Counter: "subsection", Number: "1.1", Anchor: "section*.2", Entity: int64(6)}, []string{"phantom"}},
		{"equation anchor suffix", &LabelRecord{Name: "tab", Counter: "subsection", Number: `V\,B`, Anchor: "equation.24", Entity: int64(44)}, []string{"eq24"}},
		{"equation anchor, no such tag", &LabelRecord{Name: "f1", Counter: "section", Number: "1", Anchor: "equation.1.9", Entity: int64(44)}, nil},
	} {
		got := e.foreignAnchorBlocks(test.label)
		if len(got) != len(test.want) || len(got) == 1 && blockIDs(got)[0] != test.want[0] {
			t.Errorf("%s: %v, want %v", test.name, blockIDs(got), test.want)
		}
	}
}

// The numbered section 1 has the anchor section.1 in the PDF: a label on a starred anchor behind it is the mark of a \phantomsection, and its
// \nameref, which prints the title of the section, leads to the mark. Without that anchor (revtex) the starred one is the heading's own.
func TestAMarkBehindANumberedHeading(t *testing.T) {
	e := treeHeadingEvidence()
	label := &LabelRecord{Name: "m", Counter: "section", Number: "2", Anchor: "section*.7", Title: "Methods", HasTitle: true,
		Entity: int64(5), TargetEntity: int64(5), TreeHeading: 5, HasTreeHeading: true, Seq: int64(50)}
	own := e.treeHeadingBlocks(label)
	if len(own) != 1 {
		t.Fatalf("the heading with a starred anchor of its own: %v", blockIDs(own))
	}
	e.titles = map[any]string{"m": "Methods"}
	target := &Target{record: label, Label: "m", Number: "2", Block: "none"}
	if e.namerefUse(target, "Methods") {
		t.Error("the name of a heading leads to a block without it")
	}
	e.input.AnchorPages = map[string]int64{"section.2": 1}
	if got := e.treeHeadingBlocks(label); got != nil {
		t.Errorf("the mark belongs to %v", blockIDs(got))
	}
	if !e.namerefUse(target, "Methods") || e.namerefUse(target, "Results") {
		t.Error("the \\nameref of a mark")
	}
}

// A label of a \phantomsection before any number is a mark where something refers to it; REVTeX's FirstPage is none.
func TestABareMarkIsOneThatALinkLeadsTo(t *testing.T) {
	e := treeHeadingEvidence()
	label := &LabelRecord{Name: "m", Anchor: "section*.1", Entity: int64(0), Seq: int64(1)}
	if e.bareMark(label) {
		t.Error("a label that nothing refers to")
	}
	e.input.References = append(e.input.References, &ReferenceRecord{Target: "m"})
	if !e.bareMark(label) || e.bareMark(&LabelRecord{Name: "m", Anchor: "section.1"}) {
		t.Error("the mark of a \\phantomsection")
	}
}

// papers5/1185: an IEEEtran journal `\subsubsection*{...}\label{...}` after an align sets no
// anchor of its own: the label carries the numbered subsection's counter, number and tree
// heading, but hyperref's `equation.50` anchor. The align's numbered last row prints (50)
// only in its formula's row label cell, with no trailing text span: the label names that
// row's display, at the PDF link's destination, not the numbered heading. A second display
// printing (50) leaves it unbound: the anchor's display must be unique.
func TestForeignEquationAnchorNamesAlignRowPrintingItsTag(t *testing.T) {
	e := treeHeadingEvidence()
	row := func(number string) string {
		return `<math display="block"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>` + number +
			`</mtext></mtd><mtd columnalign="right"><mrow/></mtd><mtd columnalign="left"><mi>x</mi></mtd></mtr></mtable></math>`
	}
	e.input.Maths = append(e.input.Maths,
		MathRecord{Formula: int64(8422), MathML: row("(49)")},
		MathRecord{Formula: int64(8423), MathML: row("(50)")})
	e.blocks = append(e.blocks,
		formulaDisplay("eq49", int64(168), int64(8422)),
		formulaDisplay("eq50", int64(168), int64(8423)))
	label := &LabelRecord{Name: "proof: safe in k+1", Counter: "section", Number: "2", Anchor: "equation.50",
		Entity: int64(99), TargetEntity: int64(5), TreeHeading: 5, HasTreeHeading: true, Seq: int64(50)}
	if got := e.treeHeadingBlocks(label); got != nil {
		t.Fatalf("numbered tree heading binds a foreign equation anchor: %v", blockIDs(got))
	}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "eq50" {
		t.Fatalf("label targets %v, want the align row printing (50)", got)
	}
	e.blocks = append(e.blocks, formulaDisplay("eq50dup", int64(169), int64(8423)))
	if got := e.foreignAnchorBlocks(label); len(got) == 1 && got[0].ID == "eq50" {
		t.Fatalf("two displays printing (50) bound the label to %v, want unbound", blockIDs(got))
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

// A heading does not own a starred anchor whose PDF destination is on a page it does not print on, nor on the next.
func TestTreeHeadingDoesNotOwnAnAnchorSetElsewhere(t *testing.T) {
	label := &LabelRecord{Name: "a", Counter: "section", Number: "2", Anchor: "section*.9", TreeHeading: 5, HasTreeHeading: true}
	for _, test := range []struct {
		name  string
		pages map[string]int64
		owned bool
	}{
		{"destination not read", nil, true},
		{"destination on the heading's page", map[string]int64{"section*.9": 7}, true},
		{"heading on the page after its anchor", map[string]int64{"section*.9": 6}, true},
		{"anchor two pages before the heading", map[string]int64{"section*.9": 5}, false},
		{"anchor on a page after the heading", map[string]int64{"section*.9": 8}, false},
	} {
		e := treeHeadingEvidence()
		e.input = &StreamInput{AnchorPages: test.pages}
		e.entityBlocks(5)[0].Pages = []any{int64(7)}
		if got := e.treeHeadingBlocks(label); (len(got) == 1) != test.owned {
			t.Errorf("%s: %v, want owned %t", test.name, blockIDs(got), test.owned)
		}
	}
}

// A label right behind an unnumbered run-in heading names that heading, whatever number and anchor were left before it.
func TestLabelOfAnUnnumberedRunInHeading(t *testing.T) {
	record := func(change func(*LabelRecord)) *LabelRecord {
		label := &LabelRecord{Name: "a", Seq: int64(21), Entity: int64(7), Counter: "section", Number: "2", Anchor: "equation.4", TreeHeading: 5, HasTreeHeading: true}
		change(label)
		return label
	}
	for _, test := range []struct {
		name  string
		label *LabelRecord
		want  string
	}{
		{"behind an equation", record(func(*LabelRecord) {}), "runin"},
		{"behind the heading above", record(func(l *LabelRecord) { l.Anchor = "section.2" }), "runin"},
		{"with an anchor of its own", record(func(l *LabelRecord) { l.Anchor = "section*.4" }), "numbered"},
		{"later in the text", record(func(l *LabelRecord) { l.Seq = int64(30); l.Anchor = "section.2" }), "numbered"},
		{"of a formula", record(func(l *LabelRecord) { l.Formula = int64(3) }), ""},
		{"of a figure", record(func(l *LabelRecord) { l.Counter = "figure"; l.Anchor = "figure.2"; l.HasTreeHeading = false }), ""},
	} {
		e := treeHeadingEvidence()
		e.input.HeadingContexts = []HeadingContextRecord{{Seq: int64(20), Entity: int64(7), Counter: "paragraph", RunIn: true}}
		got := ""
		if blocks := e.specialTargetBlocks(test.label); len(blocks) == 1 {
			got = blocks[0].ID
		}
		if got != test.want {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
	e := treeHeadingEvidence()
	e.input.HeadingContexts = []HeadingContextRecord{{Seq: int64(20), Entity: int64(5), Counter: "paragraph", RunIn: true}}
	numbered := record(func(l *LabelRecord) { l.Entity = int64(5) })
	if blocks := e.unnumberedRunInBlocks(numbered); blocks != nil {
		t.Errorf("a heading with a number: got %v", blocks[0].ID)
	}
}
