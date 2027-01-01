package browser

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// repeatedHeadBlocks is a paragraph holding a longtable whose formula head row is printed on two
// pages (rows [0 1], then [0 2]), and the formula's node.
func repeatedHeadBlocks() ([]projectedNode, map[string]any) {
	grid := tablefixture.Grid([][]tablefixture.Cell{
		{{Math: true}, {Text: "Name"}}, {{Text: "a"}, {Text: "b"}}, {{Text: "c"}, {Text: "d"}},
	}, nil)
	fragments, _ := grid["native_fragments"].([]any)
	natives, _ := asMap(fragments[0])["rows"].([]any)
	grid["native_fragments"] = []any{
		map[string]any{"page": int64(1), "rows": []any{natives[0], natives[1]}, "rules": []any{}},
		map[string]any{"page": int64(2), "rows": []any{natives[0], natives[2]}, "rules": []any{}},
	}
	nodes := map[string]any{"n-fixture-0-0": map[string]any{"id": "n-fixture-0-0", "type": "math",
		"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>n</mi></math>`, "children": []any{}}}
	blocks := []projectedNode{readNode(map[string]any{"id": "n-p", "type": "paragraph", "content": []any{tablefixture.Span("t", grid)}}, "content")}
	return blocks, nodes
}

// The page shows a repeated head row's formula without its id (html.Paper.repeatCopy): the check
// expects exactly that copy, id "" and no rows, and refuses a copy that holds the id again or a first
// print that lost it.
func TestRepeatedRowFormulaExpectedWithoutAnchor(t *testing.T) {
	blocks, nodes := repeatedHeadBlocks()
	projected := shownBlocks(blocks)
	formula := ojson.Plain(mathInventory(asMap(nodes["n-fixture-0-0"]), nil, 0, nil, mathexport.PaperLetters{}, nil, nil))
	withID := asMap(formula)
	copied := map[string]any{"id": "", "tree": withID["tree"], "rows": []any{}}
	page := func(math ...any) map[string]any {
		return map[string]any{"blocks": projected, "structures": []any{}, "math": math}
	}
	verifyBlocksAndMath("../../..", readDOM(page(withID, copied)), nil, blocks, nil, nodes, nil, 0, nil, nil, nil)
	for name, math := range map[string][]any{"the copy holds the id": {withID, withID}, "the first print lost it": {copied, copied},
		"one print": {withID}} {
		message := failure(func() {
			verifyBlocksAndMath("../../..", readDOM(page(math...)), nil, blocks, nil, nodes, nil, 0, nil, nil, nil)
		})
		if !strings.HasPrefix(message, "Browser changed paper MathML") {
			t.Errorf("%s: %q", name, message)
		}
	}
}

func TestRepeatedFormulaKeepsTheReferenceAndOriginalAnchor(t *testing.T) {
	node := map[string]any{"id": "m", "type": "math", "children": []any{},
		"mathml":  `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtext>Using Inequality 3</mtext></math>`,
		"content": []any{map[string]any{"type": "reference", "mtext": "Using Inequality 3", "text": "3", "target": "cell"}}}
	original := mathInventory(node, nil, 0, nil, mathexport.PaperLetters{}, nil, nil)
	repeated := shownMath(original, true)
	want := []any{map[string]any{"href": "#cell", "text": "3", "label": "Using Inequality 3", "focusable": true}}
	if original.Get("id") != "m" || repeated.Get("id") != "" || !equalValues(repeated.Plain()["cellLinks"], want) {
		t.Fatalf("formula identity or cell link changed: original %v, repeated %v", original, repeated)
	}
}

func TestRepeatedPictureAnchors(t *testing.T) {
	blocks, nodes := repeatedHeadBlocks()
	nodes["n-p"] = blocks[0].record()
	grid := fetchMap(asMap(blocks[0].body.list()[0]), "grid")
	picture := map[string]any{"type": "image", "id": "disk", "long_description": "A disk."}
	asMap(fetchList(grid, "cells")[1])["content"] = []any{picture}
	order := []any{"n-p"}
	view := readPaper("../../..", map[string]any{"nodes": nodes, "block_order": order, "main_block_order": order})
	spans := imageSpans(view)
	if len(spans) != 2 || spans[0].id.raw != "disk" || spans[1].id.raw != "disk-print-2" || picture["id"] != "disk" {
		t.Errorf("image prints: %v", spans)
	}
	if got := strings.Join(pageAnchors(view), ","); got != "main,disk-description,disk-details,disk-summary" {
		t.Errorf("disclosures: %s", got)
	}
}

// shownBlocks are the blocks as the browser inventory reads them.
func shownBlocks(blocks []projectedNode) []any {
	projected := []any{}
	for _, block := range blocks {
		content := []any{}
		for _, span := range block.body.list() {
			content = append(content, withoutSources(browserSpan("../../..", asMap(span))))
		}
		projected = append(projected, mergeMaps(block.record(), map[string]any{"content": content}))
	}
	return projected
}

func TestBrowserMustShowTheRecordedFormulaColours(t *testing.T) {
	blocks, nodes := repeatedHeadBlocks()
	projected := shownBlocks(blocks)
	black := asMap(nodes["n-fixture-0-0"])
	red := mergeMaps(black, map[string]any{"math_colors": []any{map[string]any{"path": "/math", "color": "#ff0000"}}})
	nodes["n-fixture-0-0"] = red
	verify := func(shown map[string]any) string {
		first := asMap(ojson.Plain(mathInventory(shown, nil, 0, nil, mathexport.PaperLetters{}, nil, nil)))
		math := []any{first, map[string]any{"id": "", "tree": first["tree"], "rows": []any{}}}
		return failure(func() {
			verifyBlocksAndMath("../../..", readDOM(map[string]any{"blocks": projected, "structures": []any{}, "math": math}), nil, blocks, nil, nodes, nil, 0, nil, nil, nil)
		})
	}
	if message := verify(red); message != "" {
		t.Errorf("the recorded colour is refused: %s", message)
	}
	blue := mergeMaps(black, map[string]any{"math_colors": []any{map[string]any{"path": "/math", "color": "#0000ff"}}})
	for name, shown := range map[string]map[string]any{"no colour": black, "another colour": blue} {
		if message := verify(shown); !strings.HasPrefix(message, "Browser changed paper MathML") {
			t.Errorf("%s: %q", name, message)
		}
	}
}

func TestFormulaColoursAreReadFromTheDocumentAlone(t *testing.T) {
	node := map[string]any{"id": "m", "type": "math", "children": []any{},
		"mathml":      `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>a</mi><mi>b</mi></math>`,
		"math_colors": []any{map[string]any{"path": "/math/mi[1]", "color": "#ff0000"}}}
	page := func(first, second string) []any {
		leaf := func(text, color string) any {
			return map[string]any{"tag": "mi", "children": []any{text}, "color": color}
		}
		return []any{map[string]any{"tree": map[string]any{"tag": "math", "children": []any{leaf("a", first), leaf("b", second)}}}}
	}
	recorded := []formulaRuns{recordedRuns(node, nil)}
	if message := failure(func() { verifyMathColors(page("#ff0000", "#000000"), recorded) }); message != "" {
		t.Errorf("the recorded colours are refused: %s", message)
	}
	if message := failure(func() { verifyMathColors(page("#000000", "#ff0000"), recorded) }); !strings.HasPrefix(message, "Browser shows formula 0") {
		t.Errorf("two parts with swapped colours: %q", message)
	}
	hidden := []formulaRuns{recordedRuns(node, map[string]bool{"#ff0000": true})}
	if message := failure(func() { verifyMathColors(page("#000000", "#000000"), hidden) }); message != "" {
		t.Errorf("a hidden ink is the text's colour: %s", message)
	}
}

func TestInkHiddenOnThePageIsPaintedOnAFill(t *testing.T) {
	rule := map[string]any{"type": "rule", "color": "#0000ff", "width_sp": int64(6000000), "margin_left_sp": int64(0),
		"margin_right_sp": int64(-6000000), "height_sp": int64(655360), "depth_sp": int64(0)}
	math, hidden := map[string]any{"type": "math", "node": "m"}, map[string]bool{"#ffffff": true}
	for name, content := range map[string][]any{"fill": {rule, math}, "page": {math}} {
		formulas := formulasOf("../../..", content, hidden)
		if len(formulas) != 1 || formulas[0].hidden["#ffffff"] != (name == "page") {
			t.Errorf("%s: %v", name, formulas)
		}
	}
}

// The document writes a row's number first and the page shows it last (labelsRight): a number is compared on its own.
func TestNumbersAreComparedOnTheirOwn(t *testing.T) {
	const label = `<mtd intent=":equation-label"><mtext>`
	node := map[string]any{"id": "m", "type": "math", "children": []any{},
		"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable>` +
			`<mtr>` + label + `(1)</mtext></mtd><mtd><mi>a</mi></mtd><mtd><mi>b</mi><mi>c</mi></mtd></mtr>` +
			`<mtr>` + label + `</mtext></mtd><mtd><mi>d</mi></mtd><mtd><mi>e</mi></mtd></mtr>` +
			`<mtr>` + label + `(T)</mtext></mtd><mtd><mi>f</mi></mtd><mtd><mi>g</mi></mtd></mtr></mtable></math>`,
		"math_colors": []any{
			map[string]any{"path": "/math/mtable[1]/mtr[1]/mtd[3]/mi[1]", "color": "#ff0000"},
			map[string]any{"path": "/math/mtable[1]/mtr[3]/mtd[1]", "color": "#0000ff"}}}
	recorded := []formulaRuns{recordedRuns(node, nil)}
	const black, red, blue = "#000000", "#ff0000", "#0000ff"
	// page colours a, b, c, (1) and (T); last puts the numbers at the end of their rows.
	page := func(last bool, a, b, c, one, tag string) []any {
		cell := func(text, color, intent string) any {
			return map[string]any{"tag": "mtd", "attributes": map[string]any{"intent": intent}, "color": color, "children": []any{text}}
		}
		row := func(number any, cells ...any) any {
			if last {
				return map[string]any{"tag": "mtr", "children": append(cells, number)}
			}
			return map[string]any{"tag": "mtr", "children": append([]any{number}, cells...)}
		}
		number := func(text, color string) any { return cell(text, color, ":equation-label") }
		table := map[string]any{"tag": "mtable", "children": []any{
			row(number("(1)", one), cell("a", a, ""), cell("b", b, ""), cell("c", c, "")),
			row(cell("", black, ""), cell("d", black, ""), cell("e", black, "")),
			row(number("(T)", tag), cell("f", black, ""), cell("g", black, ""))}}
		return []any{map[string]any{"tree": map[string]any{"tag": "math", "children": []any{table}}}}
	}
	for name, last := range map[string]bool{"moved": true, "not moved": false} {
		if message := failure(func() { verifyMathColors(page(last, black, red, black, black, blue), recorded) }); message != "" {
			t.Errorf("%s: the recorded colours are refused: %s", name, message)
		}
		for swapped, observed := range map[string][]any{
			"two terms":           page(last, red, black, black, black, blue),
			"two numbers":         page(last, black, red, black, blue, black),
			"a term and a number": page(last, black, black, black, red, blue),
			"a black number":      page(last, black, red, black, black, black),
		} {
			if message := failure(func() { verifyMathColors(observed, recorded) }); !strings.HasPrefix(message, "Browser shows formula 0") {
				t.Errorf("%s, %s swapped: %q", name, swapped, message)
			}
		}
	}
}
