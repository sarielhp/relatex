package reading

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/textstyle"
)

func mathBlock(id, kind string, entity any, formula int64, occurrence string) *Block {
	return &Block{
		ID: id, Type: kind, Entity: entity, Pages: []any{int64(1)},
		Content: []*Span{
			{Type: "text", Text: " ", HasText: true},
			{Type: "math", Formula: formula, Occurrence: occurrence},
		},
	}
}

// equationThree: entity 3 is a display the source sets.
var equationThree = equationContext("align")

func tagRecords(formula int64, mathml string) []map[string]any { //nolint:unparam // the tagged formula is the case under test; tagstyle_test.go also passes 2
	return []map[string]any{{"kind": "math", "formula": formula, "mathml": mathml}, equationThree}
}

// A number too wide to sit beside its flush-left formula is a text row of the equation's alignment,
// below the formula (or above, tags left): the formula becomes the display block, the number its span.
func TestFlushLeftNumberOnItsOwnRow(t *testing.T) {
	cases := map[string]struct {
		blocks []*Block
		want   []string
		first  bool
	}{
		"number below": {[]*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), textBlock("n", "paragraph", int64(3), "(18)")},
			[]string{"f"}, false},
		"number above": {[]*Block{textBlock("n", "paragraph", int64(3), "(18)"), mathBlock("f", "paragraph", int64(3), 1, "o1")},
			[]string{"f"}, true},
		"another entity": {[]*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), textBlock("n", "paragraph", int64(4), "(18)")},
			[]string{"f", "n"}, false},
		"prose, no number": {[]*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), textBlock("n", "paragraph", int64(3), "as before")},
			[]string{"f", "n"}, false},
	}
	for name, test := range cases {
		e := testEvidence([]map[string]any{equationThree}, test.blocks)
		e.attachFlushLeftNumbers()
		ids := blockIDs(e.blocks)
		if len(ids) != len(test.want) || ids[0] != test.want[0] {
			t.Fatalf("%s: blocks %v, want %v", name, ids, test.want)
		}
		formula := e.blocks[0]
		if len(test.want) > 1 {
			if formula.Type != "paragraph" {
				t.Errorf("%s: formula promoted: %v", name, formula)
			}
			continue
		}
		spans := formula.Content
		number := spans[len(spans)-1]
		if test.first {
			number = spans[0]
		}
		if formula.Type != "display_math" || number.Text != "(18)" {
			t.Errorf("%s: block %v", name, formula)
		}
	}
}

func TestFlushLeftNumberJoinsItsFormula(t *testing.T) {
	const tag = `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtext> (4)</mtext></math>`
	cases := map[string]struct {
		blocks  []*Block
		records []map[string]any
		want    []string
	}{
		"flush-left equation": {[]*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), mathBlock("n", "display_math", int64(3), 2, "o2")},
			tagRecords(2, tag), []string{"f"}},
		"another entity": {[]*Block{mathBlock("f", "paragraph", int64(4), 1, "o1"), mathBlock("n", "display_math", int64(3), 2, "o2")},
			tagRecords(2, tag), []string{"f", "n"}},
		"a display that is not a tag": {[]*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), mathBlock("n", "display_math", int64(3), 2, "o2")},
			tagRecords(2, `<math><mtext>prose (4)</mtext></math>`), []string{"f", "n"}},
		"a formula with text beside it": {[]*Block{textBlock("f", "paragraph", int64(3), "where x"), mathBlock("n", "display_math", int64(3), 2, "o2")},
			tagRecords(2, tag), []string{"f", "n"}},
	}
	for name, test := range cases {
		e := testEvidence(test.records, test.blocks)
		e.attachFlushLeftNumbers()
		if ids := blockIDs(e.blocks); len(ids) != len(test.want) || ids[0] != test.want[0] {
			t.Errorf("%s: blocks %v, want %v", name, ids, test.want)
		}
		if len(test.want) == 1 {
			formula := e.blocks[0]
			if formula.Type != "display_math" || len(formula.Content) != 2 || formula.Content[1].Text != " (4)" {
				t.Errorf("%s: block %v", name, formula)
			}
			if len(e.nestedMath) != 1 || e.nestedMath[0] != "o2" {
				t.Errorf("%s: the number's formula was not consumed: %v", name, e.nestedMath)
			}
		}
	}
}

func equationContext(environment string) map[string]any {
	return map[string]any{"kind": "equation", "type": "context", "source": "latex-equation-hooks", "entity": int64(3), "environment": environment}
}

// A flush-left equation* too wide for its line, given ntheorem's empty end-mark tag, is a row of
// a display alignment with no number row: its lone formula in the equation's entity is the display.
func TestUnnumberedFlushLeftDisplayIsADisplay(t *testing.T) {
	cases := map[string]struct {
		block   *Block
		records []map[string]any
		display bool
	}{
		"equation*":      {mathBlock("f", "paragraph", int64(3), 1, "o1"), []map[string]any{equationContext("equation*")}, true},
		"another entity": {mathBlock("f", "paragraph", int64(4), 1, "o1"), []map[string]any{equationContext("equation*")}, false},
		"an alignment":   {mathBlock("f", "paragraph", int64(3), 1, "o1"), []map[string]any{equationContext("align*")}, false},
		"no equation":    {mathBlock("f", "paragraph", int64(3), 1, "o1"), nil, false},
		"text beside it": {textBlock("f", "paragraph", int64(3), "where x"), []map[string]any{equationContext("equation*")}, false},
	}
	// ntheorem: the number below the formula comes in its paragraph (books/0004).
	beside := func(text string) *Block {
		block := mathBlock("f", "paragraph", int64(3), 1, "o1")
		block.Content = append(block.Content, &Span{Type: "text", Text: text, HasText: true})
		return block
	}
	numbered, words := cases["equation*"], cases["equation*"]
	numbered.block, words.block, words.display = beside(" (45.2)"), beside(" for all x"), false
	cases["its number beside it"], cases["words behind it"] = numbered, words
	for name, test := range cases {
		e := testEvidence(test.records, []*Block{test.block})
		e.attachFlushLeftNumbers()
		if got := e.blocks[0].Type == "display_math"; got != test.display {
			t.Errorf("%s: display %v, want %v", name, got, test.display)
		}
	}
}

// A lone formula in a table cell next to a cell that prints "(11,55)" is no flush-left equation:
// the two are different cells (papers2/1182). In one cell they still join.
func TestFlushLeftNumberStaysInItsCell(t *testing.T) {
	for name, cells := range map[string][2]int64{"neighbouring cells": {1, 2}, "one cell": {3, 3}} {
		number := textBlock("n", "paragraph", int64(3), "(11,55)")
		formula := mathBlock("f", "paragraph", int64(3), 1, "o1")
		e := testEvidence([]map[string]any{equationThree}, []*Block{number, formula})
		for index, block := range []*Block{number, formula} {
			for _, span := range block.Content {
				e.origins[span] = &SpanOrigin{Table: int64(1), HasTable: true, Cell: cells[index], HasCell: true}
			}
		}
		e.attachFlushLeftNumbers()
		joined := len(e.blocks) == 1
		if joined != (cells[0] == cells[1]) {
			t.Errorf("%s: blocks %v", name, blockIDs(e.blocks))
		}
	}
}

// A formula outside any display the source sets (a table head: $T_{\rm rot}$(X) over (K), papers5/1210)
// takes no neighbouring parenthesized text as its number.
func TestFlushLeftNumberNeedsAnEquation(t *testing.T) {
	e := testEvidence(nil, []*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), textBlock("n", "paragraph", int64(3), "(K)")})
	e.attachFlushLeftNumbers()
	if ids := blockIDs(e.blocks); len(ids) != 2 || e.blocks[0].Type != "paragraph" {
		t.Errorf("blocks %v", e.blocks)
	}
}

const alignRowMathML = `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr>` +
	`<mtd intent=":equation-label"><mtext></mtext></mtd><mtd columnalign="right"><mrow/></mtd>` +
	`<mtd columnalign="left"><mrow><mi>x</mi></mrow></mtd></mtr></mtable></math>`

const holderTagOnlyMathML = `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr>` +
	`<mtd intent=":equation-label"><mtext>((by Hölder’s ineq (55.4)))</mtext></mtd><mtd columnalign="right"><mrow/></mtd>` +
	`<mtd columnalign="left"><mrow/></mtd></mtr></mtable></math>`

// An align row that prints only its word tag (an empty row with \tag{\text{(by Holder's ineq
// (55.4))}}, books/0004 page 541) sets no formula: it joins the row above as a text span and its
// formula is consumed. An empty row printing only a bare number keeps its display, as does a
// tag-only row in another entity or with no row above it.
func TestTagOnlyAlignRowJoinsPreviousRow(t *testing.T) {
	records := func(mathml string) []map[string]any {
		return []map[string]any{
			{"kind": "math", "formula": int64(1), "mathml": alignRowMathML},
			{"kind": "math", "formula": int64(2), "mathml": mathml},
		}
	}
	display := func(id string, entity, formula int64, occurrence string) *Block {
		return &Block{ID: id, Type: "display_math", Entity: entity, Pages: []any{int64(1)},
			Content: []*Span{{Type: "math", Formula: formula, Occurrence: occurrence}}}
	}
	e := testEvidence(records(holderTagOnlyMathML), []*Block{display("r1", int64(9), 1, "o1"), display("r2", int64(9), 2, "o2")})
	e.attachFlushLeftNumbers()
	if ids := blockIDs(e.blocks); len(ids) != 1 || ids[0] != "r1" {
		t.Fatalf("blocks %v, want the first row only", ids)
	}
	last := e.blocks[0].Content[len(e.blocks[0].Content)-1]
	if last.Type != "text" || last.Text != " ((by Hölder’s ineq (55.4)))" {
		t.Errorf("tag span %v", last)
	}
	if len(e.nestedMath) != 1 || e.nestedMath[0] != "o2" {
		t.Errorf("nested math %v, want the tag row consumed", e.nestedMath)
	}

	numberOnly := strings.Replace(holderTagOnlyMathML, "((by Hölder’s ineq (55.4)))", "(5)", 1)
	mathTagOnly := strings.Replace(holderTagOnlyMathML, "<mtext>((by Hölder’s ineq (55.4)))</mtext>",
		`<mtext>(by </mtext><mrow class="tag-formula"><mi>x</mi></mrow><mtext>)</mtext>`, 1)
	for name, blocks := range map[string][]*Block{
		"bare number only":      {display("r1", int64(9), 1, "o1"), display("r2", int64(9), 2, "o2")},
		"another entity":        {display("r1", int64(9), 1, "o1"), display("r2", int64(10), 2, "o2")},
		"no row above":          {display("r2", int64(9), 2, "o2")},
		"row above is no align": {display("r1", int64(9), 1, "o1"), display("r2", int64(9), 2, "o2")},
		"tag typesets math":     {display("r1", int64(9), 1, "o1"), display("r2", int64(9), 2, "o2")},
	} {
		mathml := holderTagOnlyMathML
		recs := records(mathml)
		if name == "bare number only" {
			recs = records(numberOnly)
		} else if name == "tag typesets math" {
			recs = records(mathTagOnly)
		} else if name == "row above is no align" {
			recs[0] = map[string]any{"kind": "math", "formula": int64(1), "mathml": `<math display="block"><mi>x</mi></math>`}
		}
		e := testEvidence(recs, blocks)
		e.attachFlushLeftNumbers()
		if len(e.blocks) != len(blocks) {
			t.Errorf("%s: blocks %v, want %d", name, blockIDs(e.blocks), len(blocks))
		}
	}
}

// A folded tag-only row whose tag glyphs are set in mixed faces (papers6/0519:
// \tag*{(Basic order trichotomy rule) (17)} with the words in italic, the
// parentheses and number upright) joins the row above as one span per face
// run, in the glyphs' own styles (the collector's per-glyph tag_style), never
// in the single style of its first glyph.
func TestTagOnlyAlignRowSplitsMixedFaceTag(t *testing.T) {
	regular := map[string]any{"font_id": int64(1), "family": "ptm", "series": "m", "shape": "n", "size_sp": int64(524288)}
	italic := map[string]any{"font_id": int64(2), "family": "ptm", "series": "m", "shape": "it", "size_sp": int64(524288)}
	tag := strings.Replace(holderTagOnlyMathML, "((by Hölder’s ineq (55.4)))", "(Basic order rule) (17)", 1)
	glyphStyles := []int64{1}
	for range "Basicorderrule" {
		glyphStyles = append(glyphStyles, 2)
	}
	glyphStyles = append(glyphStyles, 1, 1, 1, 1, 1)
	items := make([]any, len(glyphStyles))
	for i, style := range glyphStyles {
		items[i] = map[string]any{"type": "math", "formula": int64(2), "position": int64(i + 1), "tag": true, "tag_style": style}
	}
	records := []map[string]any{
		{"kind": "math", "formula": int64(1), "mathml": alignRowMathML},
		{"kind": "math", "formula": int64(2), "mathml": tag},
		{"kind": "flow_candidate", "owner": int64(99), "entity": int64(9), "group": "math", "items": items},
	}
	display := func(id string, formula int64, occurrence string) *Block {
		return &Block{ID: id, Type: "display_math", Entity: int64(9), Pages: []any{int64(1)},
			Content: []*Span{{Type: "math", Formula: formula, Occurrence: occurrence}}}
	}
	e := testEvidence(records, []*Block{display("r1", 1, "o1"), display("r2", 2, "o2")})
	e.textStyles = testCatalog(textstyle.Catalog{1: regular, 2: italic})

	e.attachFlushLeftNumbers()
	if len(e.blocks) != 1 {
		t.Fatalf("blocks %v, want the row above only", blockIDs(e.blocks))
	}
	content := e.blocks[0].Content
	if len(content) != 4 {
		t.Fatalf("content %+v, want math plus three tag spans", content)
	}
	want := []struct {
		text  string
		style map[string]any
	}{
		{" (", regular},
		{"Basic order rule", italic},
		{") (17)", regular},
	}
	for i, span := range content[1:] {
		if span.Type != "text" || span.Text != want[i].text || span.Style == nil || !canonjson.Equal(span.Style.record(), want[i].style) {
			t.Errorf("tag span %d %+v (style %v), want %q in %v", i, span, span.Style, want[i].text, want[i].style)
		}
	}
}

// A tag-only row whose tag mixes words with math (\ctag{... $\forall$-quantification
// rule}, papers6/0519) sets no display formula: its spans (words as text spans, the
// inner formula — the collector's inline record before the row's record — as a math
// span of its own under a synthetic occurrence) join the neighbouring row of its
// alignment, and the row's own formula is consumed. Without the inner record it
// keeps its display.
func TestTagOnlyAlignRowWithTagFormula(t *testing.T) {
	mixed := strings.Replace(holderTagOnlyMathML, "<mtext>((by Hölder’s ineq (55.4)))</mtext>",
		`<mtext>(by </mtext><mrow class="tag-formula"><mi>x</mi></mrow><mtext>)</mtext>`, 1)
	records := []map[string]any{
		{"kind": "math", "formula": int64(3), "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`},
		{"kind": "math", "formula": int64(1), "mathml": alignRowMathML},
		{"kind": "math", "formula": int64(2), "mathml": mixed},
		{"kind": "flow_candidate", "owner": int64(99), "entity": int64(9), "group": "math",
			"items": []any{map[string]any{"type": "math", "formula": int64(3), "tag": true}}},
	}
	display := func(id string, formula int64, occurrence string) *Block {
		return &Block{ID: id, Type: "display_math", Entity: int64(9), Pages: []any{int64(1)},
			Content: []*Span{{Type: "math", Formula: formula, Occurrence: occurrence}}}
	}
	e := testEvidence(records, []*Block{display("r1", 1, "o1"), display("r2", 2, "o2")})
	e.attachFlushLeftNumbers()
	if len(e.blocks) != 1 || e.blocks[0].ID != "r1" {
		t.Fatalf("blocks %v, want the host row only", blockIDs(e.blocks))
	}
	var got []string
	for _, span := range e.blocks[0].Content {
		if span.Type == "math" {
			got = append(got, "math:"+toS(span.Formula)+":"+toS(span.Occurrence))
		} else {
			got = append(got, "text:"+span.Text)
		}
	}
	want := []string{"math:1:o1", "text: (by ", "math:3:tagf-o2-3-2", "text:)"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("dismantled content %v, want %v", got, want)
	}
	if len(e.tagOccurrences) != 1 || e.tagOccurrences[0].ID != "tagf-o2-3-2" || e.tagOccurrences[0].Formula != int64(3) {
		t.Errorf("tag occurrences %v, want the inner formula's synthetic occurrence", e.tagOccurrences)
	}
	if len(e.nestedMath) != 1 || e.nestedMath[0] != "o2" {
		t.Errorf("nested math %v, want the tag row consumed", e.nestedMath)
	}

	// Without the inner formula's inline record the row keeps its display.
	e2 := testEvidence(records[:2], []*Block{display("r1", 1, "o1"), display("r2", 2, "o2")})
	e2.attachFlushLeftNumbers()
	if len(e2.blocks) != 2 || e2.blocks[1].Type != "display_math" || len(e2.tagOccurrences) != 0 {
		t.Errorf("no inner record: blocks %v occurrences %v, want the tag row's display kept", blockIDs(e2.blocks), e2.tagOccurrences)
	}
}

// TestTagOnlyAlignRowPreservesTagReferences: a cross-reference inside a folded tag-only align row
// (books/0004 equation:holder:var inside (by Holder's ineq (55.4))) stays a linked reference span
// with the tag's style on the host display block, instead of disappearing with the consumed row.
func TestTagOnlyAlignRowPreservesTagReferences(t *testing.T) {
	records := []map[string]any{
		{"kind": "math", "formula": int64(1), "mathml": alignRowMathML},
		{"kind": "math", "formula": int64(2), "mathml": holderTagOnlyMathML},
	}
	display := func(id string, formula int64, occurrence string) *Block {
		return &Block{ID: id, Type: "display_math", Entity: int64(9), Pages: []any{int64(1)},
			Content: []*Span{{Type: "math", Formula: formula, Occurrence: occurrence}}}
	}
	tagStyle := &StyleValue{key: "tag-35"}
	ref := &Span{Type: "reference", ID: "r1", Reference: int64(708), Text: "(55.4)", HasText: true, Target: "equation:holder:var"}
	e := testEvidence(records, []*Block{display("r1", 1, "o1"), display("r2", 2, "o2")})
	e.tagStyles = map[string]*StyleValue{"2": tagStyle}
	e.mathReferences = []*MathReferenceEntry{{Occurrence: "o2", Content: []*Span{ref}}}
	e.attachFlushLeftNumbers()
	if ids := blockIDs(e.blocks); len(ids) != 1 || ids[0] != "r1" {
		t.Fatalf("blocks %v, want r1 only", ids)
	}
	if len(e.mathReferences) != 0 {
		t.Fatalf("mathReferences %v, want empty after promotion", e.mathReferences)
	}
	got := e.blocks[0].Content
	if len(got) != 4 || got[1].Type != "text" || got[1].Text != " ((by Hölder’s ineq " ||
		got[2].Type != "reference" || got[2].Text != "(55.4)" || got[2].Style != tagStyle ||
		got[3].Type != "text" || got[3].Text != "))" {
		t.Fatalf("unexpected folded content: %+v", got)
	}

	// Unmatched reference text refuses to fold without mutating earlier refs.
	first := &Span{Type: "reference", ID: "r1b", Reference: int64(708), Text: "(55.4)", HasText: true, Target: "equation:holder:var"}
	mismatch := &Span{Type: "reference", ID: "r2", Reference: int64(709), Text: "(99.9)", HasText: true, Target: "eq:missing"}
	e2 := testEvidence(records, []*Block{display("r1", 1, "o1"), display("r2", 2, "o2")})
	e2.tagStyles = map[string]*StyleValue{"2": tagStyle}
	e2.mathReferences = []*MathReferenceEntry{{Occurrence: "o2", Content: []*Span{first, mismatch}}}
	e2.attachFlushLeftNumbers()
	if len(e2.blocks) != 2 || len(e2.mathReferences) != 1 || first.Style != nil {
		t.Fatalf("unmatched reference folded or mutated: blocks=%d mathRefs=%d style=%v", len(e2.blocks), len(e2.mathReferences), first.Style)
	}

	// Ambiguous short reference text or an enclosing link also refuses to fold.
	ambig := &Span{Type: "reference", ID: "r3", Reference: int64(710), Text: "5", HasText: true, Target: "eq:a"}
	e3 := testEvidence(records, []*Block{display("r1", 1, "o1"), display("r2", 2, "o2")})
	e3.mathReferences = []*MathReferenceEntry{{Occurrence: "o2", Content: []*Span{ambig}}}
	e3.attachFlushLeftNumbers()
	if len(e3.blocks) != 2 {
		t.Fatalf("ambiguous reference folded: blocks=%d", len(e3.blocks))
	}

	e4 := testEvidence(records, []*Block{display("r1", 1, "o1"), display("r2", 2, "o2")})
	e4.enclosingLinks = map[any]enclosingLink{"o2": {reference: int64(708)}}
	e4.attachFlushLeftNumbers()
	if len(e4.blocks) != 2 {
		t.Fatalf("enclosing link row folded: blocks=%d", len(e4.blocks))
	}
}
