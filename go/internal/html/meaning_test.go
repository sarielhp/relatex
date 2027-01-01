package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathexport"
)

// TestRenderMathAppliesMeanings checks that the page draws a confirmed meaning and holds a
// drafted always-confirm concept (decision 207).
func TestRenderMathAppliesMeanings(t *testing.T) {
	const (
		sourceA = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>T</mi></msup></math>`
		sourceB = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>B</mi><mi>T</mi></msup></math>`
	)
	hashA := mathexport.MeaningHash(mathexport.ParsePaper(sourceA))
	hashB := mathexport.MeaningHash(mathexport.ParsePaper(sourceB))
	document := map[string]any{"math_meanings": []any{
		map[string]any{"formula": hashA, "concept": "transpose", "node": "0", "args": []any{"0"},
			"confidence": "high", "status": "confirmed"},
		map[string]any{"formula": hashB, "concept": "transpose", "node": "0", "args": []any{"0"},
			"confidence": "high", "status": "drafted"},
	}}
	nodes := map[string]any{
		"ma": map[string]any{"id": "ma", "type": "math", "mathml": sourceA, "children": []any{}},
		"mb": map[string]any{"id": "mb", "type": "math", "mathml": sourceB, "children": []any{}},
	}
	paper := testPaper(document, nodes)
	paper.meanings = mathexport.MeaningsOf(document)
	confirmed := paper.renderMath("ma")
	if !strings.Contains(confirmed, `intent='transpose($m1)'`) || !strings.Contains(confirmed, `arg='m1'`) {
		t.Errorf("confirmed meaning not rendered: %s", confirmed)
	}
	held := paper.renderMath("mb")
	if strings.Contains(held, "intent=") || strings.Contains(held, "arg=") {
		t.Errorf("drafted transpose was not held: %s", held)
	}
}
