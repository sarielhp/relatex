package paperdoc

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"strings"
	"testing"
)

func lineMathML(class, tag string) string {
	return `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="` + class +
		`"><mtr><mtd intent=":equation-label"><mtext>` + tag + `</mtext></mtd><mtd columnalign="left"><mi>x</mi></mtd></mtr></mtable></math>`
}

// lineDocument builds blocks of two formulas set as lines of one display (papers6/1110), with the
// reading's continuations, and returns the builder.
func lineDocument(class string, blocks []map[string]any, continuations []any) *builder {
	reading := map[string]any{"math_rows": []any{}}
	if continuations != nil {
		reading["math_continuations"] = continuations
	}
	b := &builder{nodes: map[string]*Node{}, identity: Identity{InputSHA256: "test"}, displayed: map[string]bool{}, reading: readingOf(reading)}
	b.readContinuations()
	for _, block := range blocks {
		b.buildBlock(blockOf(block))
	}
	definitions := map[int64][]string{
		1: {lineMathML(class, "")},
		2: {lineMathML(class, "(20)")},
	}
	occurrences := []MathOccurrenceIn{{ID: "m1", Formula: 1}, {ID: "m2", Formula: 2}}
	b.buildMathTyped(definitions, occurrences)
	return b
}

func mathSpan(occurrence string, formula int64) map[string]any {
	return map[string]any{"type": "math", "occurrence": occurrence, "formula": formula, "display": true}
}

func mathNodes(b *builder) []map[string]any {
	nodes := []map[string]any{}
	for _, id := range b.order {
		if node := b.nodes[id].Map(); node["type"] == "math" {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

// A multline is one display node whose MathML holds its lines, the number on the line that
// printed it, whatever formulas the collector recorded them as.
func TestMultlineIsOneMathNode(t *testing.T) {
	block := map[string]any{"id": "b1", "type": "display_math", "content": []any{mathSpan("m1", 1), mathSpan("m2", 2)}}
	b := lineDocument("multline", []map[string]any{block}, []any{map[string]any{"occurrence": "m1", "rows": []any{"m2"}}})
	display := b.nodes[b.uid("block", "b1")].Map()
	nodes := mathNodes(b)
	if len(nodes) != 1 || len(display["content"].([]any)) != 1 || !canonjson.Equal(display["children"], []any{b.uid("math", "m1")}) {
		t.Fatalf("display %v, math nodes %v", display, nodes)
	}
	mathml := nodes[0]["mathml"].(string)
	if strings.Count(mathml, "<mtr>") != 2 || !strings.Contains(mathml, `<mtext>(20)</mtext></mtd><mtd columnalign="right">`) {
		t.Fatalf("multline MathML %s", mathml)
	}
}

// An IEEEeqnarray row (papers6/0519) is one display node whose MathML is one eqnarray row of
// its cells, cell formulas recorded apart.
func TestEqnarrayCellsAreOneMathNode(t *testing.T) {
	reading := map[string]any{"math_rows": []any{},
		"math_continuations": []any{map[string]any{"occurrence": "m1", "rows": []any{"m2", "m3"}}}}
	b := &builder{nodes: map[string]*Node{}, identity: Identity{InputSHA256: "test"}, displayed: map[string]bool{}, reading: readingOf(reading)}
	b.readContinuations()
	block := map[string]any{"id": "b1", "type": "display_math", "content": []any{mathSpan("m1", 1), mathSpan("m2", 2), mathSpan("m3", 3)}}
	b.buildBlock(blockOf(block))
	cell := func(text string) string {
		return `<math xmlns="http://www.w3.org/1998/Math/MathML"><mstyle displaystyle="true"><mi>` + text + `</mi></mstyle></math>`
	}
	definitions := map[int64][]string{1: {cell("a")}, 2: {cell("=")}, 3: {cell("b")}}
	occurrences := []MathOccurrenceIn{{ID: "m1", Formula: 1}, {ID: "m2", Formula: 2}, {ID: "m3", Formula: 3}}
	b.buildMathTyped(definitions, occurrences)
	nodes := mathNodes(b)
	if len(nodes) != 1 {
		t.Fatalf("cell row holds %d math nodes, want its one joined row", len(nodes))
	}
	mathml := nodes[0]["mathml"].(string)
	if strings.Count(mathml, "<mtr>") != 1 || strings.Count(mathml, "<mtd>") != 3 ||
		!strings.Contains(mathml, `<mtable class="eqnarray">`) || !strings.Contains(mathml, `display="block"`) {
		t.Fatalf("joined cell row MathML %s", mathml)
	}
}

// An align keeps one display node per row.
func TestAlignRowsStayApart(t *testing.T) {
	blocks := []map[string]any{{"id": "b1", "type": "display_math", "content": []any{mathSpan("m1", 1)}},
		{"id": "b2", "type": "display_math", "content": []any{mathSpan("m2", 2)}}}
	b := lineDocument("align", blocks, nil)
	if nodes := mathNodes(b); len(nodes) != 2 || strings.Count(nodes[1]["mathml"].(string), "<mtr>") != 1 {
		t.Fatalf("align math nodes %v", nodes)
	}
}
