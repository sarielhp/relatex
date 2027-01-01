package browser

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/ojson"
)

// TestMathInventoryAppliesMeanings checks that the browser's expected formula is the page's
// projection with the document's exported meanings (decision 207).
func TestMathInventoryAppliesMeanings(t *testing.T) {
	const source = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>T</mi></msup></math>`
	root := mathexport.ParsePaper(source)
	hash := mathexport.MeaningHash(root)
	meanings := mathexport.Meanings{hash: {{
		Formula: hash, Concept: "transpose", Node: "0", Args: []string{"0"},
		Confidence: "high", Status: mathexport.MeaningConfirmed,
	}}}
	node := map[string]any{"id": "m", "type": "math", "mathml": source, "children": []any{}}
	got := generate(mathInventory(node, nil, 0, meanings, mathexport.PaperLetters{}, nil, nil))
	for _, want := range []string{"intent", "transpose($m1)", `"arg"`, `"m1"`} {
		if !strings.Contains(got, want) {
			t.Errorf("browser formula lacks %q: %s", want, got)
		}
	}
	pageRoot := mathexport.ParsePaper(source)
	if alt := mathexport.AltText(pageRoot); alt != "" {
		pageRoot.SetAttribute("alttext", alt)
	}
	mathexport.FitToPage(pageRoot, 0)
	page := mathTree(mathexport.ParseRaw(mathexport.ProjectPageMeanings(pageRoot, node, nil, hash, meanings, nil)))
	if !equalValues(ojson.Plain(mathInventory(node, nil, 0, meanings, mathexport.PaperLetters{}, nil, nil).Get("tree")), ojson.Plain(page)) {
		t.Errorf("browser projection differs from the page")
	}
}

// TestMathInventoryAppliesExtendedMeaning checks that the browser's expected formula accepts
// an Extended concept intent exactly (decision 207).
func TestMathInventoryAppliesExtendedMeaning(t *testing.T) {
	const source = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>S</mi><mo>macron</mo></mover></math>`
	root := mathexport.ParsePaper(source)
	hash := mathexport.MeaningHash(root)
	meanings := mathexport.Meanings{hash: {{
		Formula: hash, Concept: "closure", Node: "0", Args: []string{"0"},
		Confidence: "high", Status: mathexport.MeaningConfirmed,
	}}}
	node := map[string]any{"id": "m", "type": "math", "mathml": source, "children": []any{}}
	got := generate(mathInventory(node, nil, 0, meanings, mathexport.PaperLetters{}, nil, nil))
	for _, want := range []string{"intent", "closure($m1)", `"arg"`, `"m1"`} {
		if !strings.Contains(got, want) {
			t.Errorf("browser formula lacks %q: %s", want, got)
		}
	}
}
