package htmlkit

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// MustTableLayout builds the layout from a table read and panics if either step fails.
func MustTableLayout(table *tablemodel.Table, records *tablemodel.TableRecords, err error) (*tablemodel.Layout, *tablemodel.TableRecords) {
	if err != nil {
		panic(err)
	}
	layout, err := tablemodel.NewLayout(table)
	if err != nil {
		panic(err)
	}
	return layout, records
}

// TableNameNode is the table_grid a table_float names with its first caption (a11y-804): the ids of
// the table and of its caption. A float of several top-level tables (subtables with their own
// captions) names none, a presumed layout keeps role="presentation" (an aria-labelledby would
// override it, a11y-802), and nested tables are never reached: they sit in a grid's cells.
func TableNameNode(root string, float *paperdoc.Node, nodes map[string]*paperdoc.Node) (table, caption string, named bool) {
	if float == nil || float.Type != "table_float" {
		return "", "", false
	}
	for _, child := range float.Children {
		if node := nodes[child]; node != nil && node.Type == "float_caption" {
			caption = child
			break
		}
	}
	if caption == "" {
		return "", "", false
	}
	if CaptionHasMathNode(float, nodes) {
		return "", "", false // a caption with formulas is read where it stands, never copied as a name (decision 196, item 14)
	}
	spans := topLevelTableSpans(float, nodes)
	if len(spans) != 1 || spans[0].Grid == nil || tablemodel.PresentationalRecord(root, spans[0].Grid.Map(), gridNodeTypes(spans[0].Grid, nodes)) {
		return "", "", false
	}
	if spans[0].ID == nil {
		failLookup("id")
	}
	return *spans[0].ID, caption, true
}

// TableNamesOf are the tables every table_float in a document's nodes names, by table_grid id.
func TableNamesOf(root string, nodes map[string]*paperdoc.Node) map[string]string {
	names := map[string]string{}
	for _, float := range nodes {
		if table, caption, named := TableNameNode(root, float, nodes); named {
			names[table] = caption
		}
	}
	return names
}

// FigureGroupedNode says whether a float's <figure> is a plain group (decision 183, amendment 1). A
// figure is named once: a float with a figcaption is named by it natively (HTML-AAM), a caption
// written as a division between the float's blocks is read once where it stands, and neither
// carries an aria-labelledby. A table_float whose table the caption names (TableNameNode) names the
// caption once, at the table: its figure is role="group".
func FigureGroupedNode(root string, float *paperdoc.Node, nodes map[string]*paperdoc.Node) bool {
	_, _, named := TableNameNode(root, float, nodes)
	return named || CaptionHasMathNode(float, nodes)
}

// CaptionHasMathNode says whether a float's first caption holds a formula. Browsers flatten MathML in an
// accessible name to raw glyphs (invisible operators, math-alphanumeric letters), so such a caption names
// neither its table nor its figure: the float is a plain group and the caption, MathML intact, is read
// where it stands.
func CaptionHasMathNode(float *paperdoc.Node, nodes map[string]*paperdoc.Node) bool {
	if float == nil {
		return false
	}
	for _, child := range float.Children {
		if node := nodes[child]; node != nil && node.Type == "float_caption" {
			return holdsMath(node, nodes)
		}
	}
	return false
}

func holdsMath(node *paperdoc.Node, nodes map[string]*paperdoc.Node) bool {
	if node == nil {
		return false
	}
	for _, span := range node.Content {
		if span != nil && span.Type == "math" {
			return true
		}
	}
	for _, child := range node.Children {
		if holdsMath(nodes[child], nodes) {
			return true
		}
	}
	return false
}

// topLevelTableSpans are the table_grid spans the float holds in its blocks' content.
func topLevelTableSpans(float *paperdoc.Node, nodes map[string]*paperdoc.Node) []*paperdoc.Span {
	spans := []*paperdoc.Span{}
	var walk func(*paperdoc.Node)
	walk = func(node *paperdoc.Node) {
		if node == nil {
			return
		}
		for _, span := range node.Content {
			if span != nil && span.Type == "table_grid" {
				spans = append(spans, span)
			}
		}
		for _, child := range node.Children {
			next := nodes[child]
			if next == nil || next.Type == "figure_float" || next.Type == "table_float" {
				continue // a nested float names its own table
			}
			walk(next)
		}
	}
	walk(float)
	return spans
}

func gridNodeTypes(grid *paperdoc.Grid, nodes map[string]*paperdoc.Node) map[string]any {
	types := map[string]any{}
	if grid == nil {
		return types
	}
	for _, cell := range grid.Cells {
		for _, id := range cellNodeIDs(cell) {
			collectNodeType(id, nodes, types)
		}
	}
	return types
}

func collectNodeType(id string, nodes map[string]*paperdoc.Node, types map[string]any) {
	if id == "" || types[id] != nil {
		return
	}
	node := nodes[id]
	if node == nil {
		return
	}
	types[id] = map[string]any{"type": node.Type}
	for _, childID := range node.Children {
		collectNodeType(childID, nodes, types)
	}
}
