package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// tableNamePaper is a paper whose table caption "cap" holds one paragraph, with a 2x2
// table_grid span for every given id (a data table, not a presumed layout).
func tableNamePaper(tableIDs ...string) *Paper {
	nodes := map[string]any{
		"cap": map[string]any{"id": "cap", "type": "float_caption", "children": []any{"ct"}},
		"ct":  map[string]any{"id": "ct", "type": "paragraph", "children": []any{}, "content": []any{map[string]any{"type": "text", "text": "Table 1: A table."}}},
	}
	children := []any{"cap"}
	for _, id := range tableIDs {
		nodes[id] = map[string]any{"id": id, "type": "paragraph", "children": []any{},
			"content": []any{map[string]any{"type": "table_grid", "id": id, "grid": testGrid(2, 2, nil, nil)}}}
		children = append(children, id)
	}
	nodes["f"] = map[string]any{"id": "f", "type": "table_float", "children": children}
	return testPaper(map[string]any{}, nodes)
}

// TestTableInACaptionedFloatIsNamedByItsCaption: table navigation names the table by the float's
// caption, whose figcaption still names the figure (a11y-804), top or bottom caption.
func TestTableInACaptionedFloatIsNamedByItsCaption(t *testing.T) {
	for _, order := range [][]string{{"cap", "t1"}, {"t1", "cap"}} {
		paper := tableNamePaper("t1")
		paper.doc.Nodes["f"].Children = order
		page := paper.RenderNode("f")
		for _, want := range []string{`<figure id="f" data-structure="table_float" class="table_float" style="margin:0" role="group" aria-label="Table 1">`,
			`<table id="t1" aria-labelledby="cap" data-kind="table_grid"`} {
			if !strings.Contains(page, want) {
				t.Errorf("%v: missing %q in %s", order, want, page)
			}
		}
	}
}

// TestTablesAreUnnamedWithoutOneCaptionAndTable: two top-level tables in one float (subtables,
// each with its own caption) get no shared name; a table outside a float gets none either.
func TestTablesAreUnnamedWithoutOneCaptionAndTable(t *testing.T) {
	two := tableNamePaper("t1", "t2").RenderNode("f")
	if strings.Contains(two, `aria-labelledby="cap" data-kind`) || strings.Count(two, "aria-labelledby") != 0 {
		t.Errorf("two tables share the float's caption: %s", two)
	}
	outside := tableNamePaper("t1").RenderNode("t1")
	if strings.Contains(outside, "aria-labelledby") {
		t.Errorf("a table outside a float is named: %s", outside)
	}
}

// TestANestedFloatNamesItsOwnTable: an outer table_float does not reach into a float it holds,
// so a table never gets two names (the browser check reads them from an unordered map).
func TestANestedFloatNamesItsOwnTable(t *testing.T) {
	paper := tableNamePaper("t1")
	paper.doc.Nodes["cap2"] = testNode(map[string]any{"id": "cap2", "type": "float_caption", "children": []any{}})
	paper.doc.Nodes["inner"] = testNode(map[string]any{"id": "inner", "type": "table_float", "children": []any{"cap2", "t1"}})
	paper.doc.Nodes["f"].Children = []string{"cap", "inner"}
	if names := htmlkit.TableNamesOf("../../..", paper.doc.Nodes); len(names) != 1 || names["t1"] != "cap2" {
		t.Errorf("a nested float's table is named %v, want t1 by cap2", names)
	}
}

func TestTableWithMathCaptionGetsAltTextAriaLabel(t *testing.T) {
	paper := tableNamePaper("t1")
	paper.doc.Nodes["m1"] = testNode(map[string]any{
		"id":       "m1",
		"type":     "math",
		"mathml":   `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>x</mi><mn>2</mn></msup></math>`,
		"children": []any{},
	})
	paper.doc.Nodes["ct"].Content = testSpans([]any{
		map[string]any{"type": "text", "text": "Values of "},
		map[string]any{"type": "math", "node": "m1"},
		map[string]any{"type": "text", "text": "."},
	})
	page := paper.RenderNode("f")
	for _, want := range []string{
		`<figure id="f" data-structure="table_float" class="table_float" style="margin:0" role="group">`,
		`<table id="t1" aria-label="Values of x^2." data-kind="table_grid"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in %s", want, page)
		}
	}
	if strings.Contains(page, `aria-labelledby="cap"`) {
		t.Errorf("math caption table should use aria-label, not aria-labelledby: %s", page)
	}
}

func TestMathCaptionNamesIncludePrintedLinks(t *testing.T) {
	p := tableNamePaper("t1")
	p.doc.Nodes["m"] = testNode(map[string]any{"type": "math", "id": "m", "children": []any{},
		"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`})
	p.doc.Nodes["ct"].Content = testSpans([]any{
		map[string]any{"type": "text", "text": "Values of "},
		map[string]any{"type": "math", "node": "m"},
		map[string]any{"type": "text", "text": " from Figure "},
		referenceSpan("4", "plot"),
		map[string]any{"type": "text", "text": "."},
	})
	p.doc.Nodes["plot"] = testNode(map[string]any{"type": "figure_float", "id": "plot", "children": []any{}})
	page := p.RenderNode("f")
	for _, want := range []string{`aria-label="Values of x from Figure 4."`, `href="#plot">4</a>`} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in %s", want, page)
		}
	}
}

func TestCaptionPictureNamesTableWithoutDisclosure(t *testing.T) {
	p := tableNamePaper("t1")
	p.doc.Nodes["ct"].Content = testSpans([]any{map[string]any{"type": "text", "text": "Table 1. Measurements for"}})
	p.doc.Nodes["pic"] = testNode(map[string]any{"type": "paragraph", "id": "pic", "content": []any{
		map[string]any{"type": "image", "alt": "Curve A & B", "long_description": "Additional information."},
	}})
	caption := p.doc.Nodes["cap"]
	caption.Children = append(caption.Children, "pic")
	p.nameTables(p.doc.Nodes["f"])
	if got := p.tableName(p.doc.Nodes["t1"].Content[0]); got != ` aria-label="Table 1. Measurements for Curve A &amp; B"` {
		t.Errorf("table would read the disclosure: %s", got)
	}
}

func TestTableParagraphFocus(t *testing.T) {
	p := tableNamePaper("t1", "t2")
	p.doc.Labels = map[string]*paperdoc.Label{"result": {Target: "t1", Status: "verified"}}
	for _, id := range []string{"t1", "t2"} {
		opening, _, _ := strings.Cut(p.RenderNode(id), ">")
		if strings.Contains(opening, `tabindex="-1"`) != (id == "t1") {
			t.Errorf("wrong keyboard destination: %s", opening)
		}
	}
}

// In a document known to be in English the formulas of the name are words, apart from the letters beside them.
func TestTableNameSaysItsFormulasInWords(t *testing.T) {
	t.Parallel()
	paper := tableNamePaper("t1")
	paper.doc.Language = map[string]any{"tag": "en", "source": "detected"}
	paper.doc.Nodes["m1"] = testNode(map[string]any{"id": "m1", "type": "math", "children": []any{},
		"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>x</mi><mn>2</mn></msup></math>`})
	paper.doc.Nodes["ct"].Content = testSpans([]any{
		map[string]any{"type": "text", "text": "Values of 3"},
		map[string]any{"type": "math", "node": "m1"},
		map[string]any{"type": "text", "text": "."},
	})
	if page, want := paper.RenderNode("f"), `aria-label="Values of 3 x superscript 2."`; !strings.Contains(page, want) {
		t.Errorf("missing %q in %s", want, page)
	}
}
