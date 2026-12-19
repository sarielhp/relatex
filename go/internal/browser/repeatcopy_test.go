package browser

import (
	"strings"
	"testing"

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
	projected := []any{}
	for _, block := range blocks {
		content := []any{}
		for _, span := range block.body.list() {
			content = append(content, withoutSources(browserSpan("../../..", asMap(span))))
		}
		projected = append(projected, mergeMaps(block.record(), map[string]any{"content": content}))
	}
	formula := ojson.Plain(mathInventory(asMap(nodes["n-fixture-0-0"]), nil, 0))
	withID := asMap(formula)
	copied := map[string]any{"id": "", "tree": withID["tree"], "rows": []any{}}
	page := func(math ...any) map[string]any {
		return map[string]any{"blocks": projected, "structures": []any{}, "math": math}
	}
	verifyBlocksAndMath("../../..", readDOM(page(withID, copied)), nil, blocks, nil, nodes, nil, 0)
	for name, math := range map[string][]any{"the copy holds the id": {withID, withID}, "the first print lost it": {copied, copied},
		"one print": {withID}} {
		message := failure(func() { verifyBlocksAndMath("../../..", readDOM(page(math...)), nil, blocks, nil, nodes, nil, 0) })
		if !strings.HasPrefix(message, "Browser changed paper MathML") {
			t.Errorf("%s: %q", name, message)
		}
	}
}

func TestRepeatedFormulaKeepsTheReferenceAndOriginalAnchor(t *testing.T) {
	node := map[string]any{"id": "m", "type": "math", "children": []any{},
		"mathml":  `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtext>Using Inequality 3</mtext></math>`,
		"content": []any{map[string]any{"type": "reference", "mtext": "Using Inequality 3", "text": "3", "target": "cell"}}}
	original := mathInventory(node, nil, 0)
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
