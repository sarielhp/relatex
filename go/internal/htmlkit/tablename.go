package htmlkit

import (
	"strings"

	"github.com/sarielhp/relatex/internal/figures"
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

// singleCaptionTable finds a table_float's sole non-presentational table_grid span and the float_caption over or under it.
func singleCaptionTable(root string, float *paperdoc.Node, nodes map[string]*paperdoc.Node) (table, caption string, ok bool) {
	if float == nil || float.Type != "table_float" {
		return "", "", false
	}
	spans := topLevelTableSpans(float, nodes)
	if len(spans) != 1 || spans[0].Grid == nil || tablemodel.PresentationalRecord(root, spans[0].Grid.Map(), gridNodeTypes(spans[0].Grid, nodes)) {
		return "", "", false
	}
	if caption = captionOfTable(float, nodes); caption == "" {
		return "", "", false
	}
	if spans[0].ID == nil {
		failLookup("id")
	}
	return *spans[0].ID, caption, true
}

// captionOfTable is the caption of the part of the float that holds its table: of two captions in one float the first can be that of a
// part without a table. Where they do not open or close the parts regularly, it is the one right above the table, as captions of tables
// stand (papers/0098: a table under its caption over a picture over its own); "" without one.
func captionOfTable(float *paperdoc.Node, nodes map[string]*paperdoc.Node) string {
	captions := []string{}
	isCaption := func(id string) bool { return nodes[id] != nil && nodes[id].Type == "float_caption" }
	for _, child := range float.Children {
		if isCaption(child) {
			captions = append(captions, child)
		}
	}
	if len(captions) < 2 {
		return strings.Join(captions, "")
	}
	groups := figures.CaptionGroups(float.Children, isCaption)
	for index, child := range float.Children {
		part := nodes[child]
		if part == nil || part.Type == "figure_float" || part.Type == "table_float" {
			continue
		}
		if len(topLevelTableSpans(part, nodes)) == 0 {
			continue
		}
		if len(groups) == 0 && index > 0 && isCaption(float.Children[index-1]) {
			return float.Children[index-1]
		}
		return groups[child]
	}
	return ""
}

// TableNameNode is the table_grid a table_float names with its first caption (a11y-804): the ids of
// the table and of its caption. A float of several top-level tables (subtables with their own
// captions) names none, a presumed layout keeps role="presentation" (an aria-labelledby would
// override it, a11y-802), and nested tables are never reached: they sit in a grid's cells.
func TableNameNode(root string, float *paperdoc.Node, nodes map[string]*paperdoc.Node) (table, caption string, named bool) {
	if explicitCaptionName(float, nodes) {
		return "", "", false
	}
	return singleCaptionTable(root, float, nodes)
}

// ExplicitTableCaptionNode returns a table_float's sole non-presentational table_grid and its caption id
// when a formula, a picture or a link needs a plain text name.
func ExplicitTableCaptionNode(root string, float *paperdoc.Node, nodes map[string]*paperdoc.Node) (table, caption string, ok bool) {
	if !explicitCaptionName(float, nodes) {
		return "", "", false
	}
	return singleCaptionTable(root, float, nodes)
}

// CaptionPlainText flattens a caption node to normalized plain text, calling mathText for each math node.
func CaptionPlainText(caption *paperdoc.Node, nodes map[string]*paperdoc.Node, mathText func(*paperdoc.Node) string) string {
	var builder strings.Builder
	appendCaptionText(&builder, caption, nodes, mathText)
	return strings.Join(strings.Fields(builder.String()), " ")
}

func appendCaptionText(builder *strings.Builder, node *paperdoc.Node, nodes map[string]*paperdoc.Node, mathText func(*paperdoc.Node) string) {
	if node == nil {
		return
	}
	for _, span := range node.Content {
		if span == nil {
			continue
		}
		switch span.Type {
		case "image":
			if namedPicture(span) {
				builder.WriteString(*span.Alt)
			}
		case "math":
			if span.Node != nil && mathText != nil {
				builder.WriteString(mathText(nodes[*span.Node]))
			}
		default:
			if span.Text != nil {
				builder.WriteString(*span.Text)
			}
		}
	}
	for _, child := range node.Children {
		if block := nodes[child]; block != nil && block.Type != "math" {
			builder.WriteByte(' ')
			appendCaptionText(builder, block, nodes, mathText)
		}
	}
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
	_, _, named := singleCaptionTable(root, float, nodes)
	return named || CaptionHasMathNode(float, nodes)
}

// namedLink is whether the page names the span's link by more than the words printed: a citation, or a reference within the paper.
func namedLink(span *paperdoc.Span) bool { return span.CitationLink != nil || span.LinkTarget != nil }

func namedPicture(span *paperdoc.Span) bool {
	return span.Type == "image" && span.ExternalLink == nil && (span.Decorative == nil || !*span.Decorative) && !UndescribedSpan(span)
}

// A reference to a whole caption also reads the picture's disclosure
// controls, and to a citation or a reference it reads the link's own name: the entry of the bibliography, "Quality of [3]" with authors, title
// and year in the middle (papers6/0484). Name the table from its printed words and alternatives instead.
func explicitCaptionName(float *paperdoc.Node, nodes map[string]*paperdoc.Node) bool {
	return captionContains(float, nodes, true)
}

// CaptionHasMathNode says whether a float's first caption holds a formula. Browsers flatten MathML in an
// accessible name to raw glyphs (invisible operators, math-alphanumeric letters), so such a caption names
// neither its table nor its figure: the float is a plain group and the caption, MathML intact, is read
// where it stands.
func CaptionHasMathNode(float *paperdoc.Node, nodes map[string]*paperdoc.Node) bool {
	return captionContains(float, nodes, false)
}

func captionContains(float *paperdoc.Node, nodes map[string]*paperdoc.Node, pictures bool) bool {
	if float == nil {
		return false
	}
	for _, child := range float.Children {
		if node := nodes[child]; node != nil && node.Type == "float_caption" {
			return holdsAlternative(node, nodes, pictures)
		}
	}
	return false
}

func holdsAlternative(node *paperdoc.Node, nodes map[string]*paperdoc.Node, pictures bool) bool {
	if node == nil {
		return false
	}
	for _, span := range node.Content {
		if span != nil && (span.Type == "math" || pictures && (namedPicture(span) || namedLink(span))) {
			return true
		}
	}
	for _, child := range node.Children {
		if holdsAlternative(nodes[child], nodes, pictures) {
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
