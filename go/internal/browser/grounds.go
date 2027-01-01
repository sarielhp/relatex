package browser

import (
	"cmp"
	"maps"
	"slices"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// groundCheck requires every span to paint exactly the ground it needs, in the text and in the cells of its rich tables:
// on a fill rule the rule's fill when its ink does not read off the rule (contrast.Grounds), and on no rule the fill the
// PDF paints behind its words (contrast.Backdrops), unless its cell's fill or the canvas is behind it already.
type groundCheck struct {
	grounds   contrast.Grounds
	backdrops contrast.Backdrops
	canvas    string
	nodes     map[string]any
}

// verifyGrounds checks the observed blocks' grounds and returns the blocks without them.
func verifyGrounds(observed []any, blocks []projectedNode, record map[string]any) []any {
	check := groundCheck{
		grounds: contrast.GroundsOf(paperdoc.FromMap(record)), backdrops: contrast.DocumentBackdrops(record),
		canvas: contrast.Canvas(record), nodes: asMap(record["nodes"]),
	}
	plain, panels := make([]any, len(observed)), contrast.PanelGrounds(paperdoc.FromMap(record))
	for index, value := range observed {
		block := asMap(value)
		rows := asList(block["content"])
		if index < len(blocks) {
			check.list(rows, blocks[index].body.list(), nil, cellGround{fill: panels[toS(block["id"])]})
		}
		plain[index] = mergeMaps(block, map[string]any{"content": withoutGrounds(rows)})
	}
	return plain
}

// cellGround is what is behind a cell's content: the cell's fill ("" for none) and the box on it that holds the whole
// content (contrast.CellBoxesOf, "" for none), which the spans paint themselves.
type cellGround struct{ fill, box string }

// list checks one content list set on a cell's ground.
func (c groundCheck) list(rows, content []any, cuts []int, base cellGround) {
	start := 0
	for _, end := range append(slices.Clone(cuts), len(content)) {
		if end = min(end, len(content), len(rows)); end > start {
			c.piece(rows[start:end], content[start:end], base)
			start = end
		}
	}
}

// piece checks the spans of one written list: a fill rule in it is behind no span of another.
func (c groundCheck) piece(rows, content []any, base cellGround) {
	behind, rules := contrast.BehindOn(content, cmp.Or(base.box, base.fill), c.backdrops), contrast.Behind(content)
	for at := range content {
		span, row := asMap(content[at]), asMap(rows[at])
		if span["type"] == "table_grid" {
			c.table(row, span, base.fill)
			continue
		}
		wanted := ""
		switch {
		case span["type"] == "rule":
		case rules[at] == "" && behind[at] != cmp.Or(base.fill, c.canvas):
			wanted = behind[at]
		case c.grounds.Carries(paperdoc.SpanFromMap(span), rules[at]):
			wanted = rules[at]
		}
		if shown, _ := row["ground"].(string); shown != wanted {
			fail("Browser shows a span on ground %q for %q: %s", shown, wanted, prefix(generate(row), 200))
		}
	}
}

// table checks the cells of a rich table, each on its own fill or that of the cell around the table. A classic table
// shows its cells' text alone, without cells or grounds in the inventory.
func (c groundCheck) table(row, span map[string]any, base string) {
	recorded := map[any]map[string]any{}
	grid, _ := span["grid"].(map[string]any)
	for _, value := range asList(grid["cells"]) {
		recorded[asMap(value)["id"]] = asMap(value)
	}
	boxes := contrast.CellBoxes(grid)
	observed, _ := row["grid"].(map[string]any)
	for _, value := range asList(observed["cells"]) {
		cell := asMap(value)
		record := recorded[cell["id"]]
		if record == nil {
			continue // no cell of the document: the comparison of the blocks refuses it
		}
		c.list(asList(cell["content"]), asList(record["content"]), c.cuts(asList(record["children"])),
			cellGround{fill: cmp.Or(contrast.CellFill(record), base), box: boxes[toS(cell["id"])]})
	}
}

// cuts are the ends of a cell's blocks (decision 198), at any depth, in order: each block's spans, and those between two
// blocks, are written as a list of their own.
func (c groundCheck) cuts(children []any) []int {
	ends := []int{}
	for _, id := range children {
		node := nodeByID(c.nodes, id)
		for _, end := range asList(node["range"]) {
			ends = append(ends, int(require[int64](end, "an integer")))
		}
		ends = append(ends, c.cuts(asList(node["children"]))...)
	}
	slices.Sort(ends)
	return slices.Compact(ends)
}

// withoutGrounds is a content list as the document records it, its cells' lists too.
func withoutGrounds(rows []any) []any {
	shown := make([]any, len(rows))
	for at, value := range rows {
		row := maps.Clone(asMap(value))
		delete(row, "ground")
		if grid, ok := row["grid"].(map[string]any); ok && grid["cells"] != nil {
			cells := slices.Clone(asList(grid["cells"]))
			for index, cell := range cells {
				cells[index] = mergeMaps(asMap(cell), map[string]any{"content": withoutGrounds(asList(asMap(cell)["content"]))})
			}
			row["grid"] = mergeMaps(grid, map[string]any{"cells": cells})
		}
		shown[at] = row
	}
	return shown
}
