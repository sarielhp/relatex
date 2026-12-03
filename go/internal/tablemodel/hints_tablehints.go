// Formerly package tablehints: applies the author's table hints (decisions 131 and 188) to the document: a table
// float named by its \label or caption number gets its header rows and columns from the hint,
// written into each of its table grids as AuthorHeaderRows and AuthorHeaderColumns; a
// key with a position ("fig:wspd#1") names one table of a float, which is how a table inside a figure
// float is named. The page, the tagged PDF, the report and the acceptance then read the author's word
// from the grid, as they read the tagging project's declared_header_rows.

package tablemodel

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/authorhints"
)

// HintSpan is a typed inline span inside a document node inspected by ApplyHints.
type HintSpan struct {
	Type string
	ID   string
	Text string
	Grid *Grid
}

// HintNode is a typed document node inspected by ApplyHints.
type HintNode struct {
	ID       string
	Type     string
	Children []string
	Content  []HintSpan
}

// HintLabel is a typed label entry inspected by ApplyHints.
type HintLabel struct {
	Target string
	Number string
}

// HintDocument is the typed document view required by ApplyHints.
type HintDocument struct {
	Nodes  map[string]*HintNode
	Labels map[string]HintLabel
}

// ApplyHints writes each table hint into the typed grids of the tables it names and returns
// the unmatched keys and the list of mutated grids.
func ApplyHints(doc *HintDocument, hints *authorhints.Hints) (unmatched []string, mutated []*Grid) {
	if doc == nil || hints == nil || len(hints.Sections[authorhints.TablesSection]) == 0 {
		return nil, nil
	}
	keys := floatKeys(doc, floatNodes(doc.Nodes))
	names := make([]string, 0, len(hints.Sections[authorhints.TablesSection]))
	for name := range hints.Sections[authorhints.TablesSection] {
		names = append(names, name)
	}
	sort.Strings(names)
	seen := map[*Grid]bool{}
	for _, name := range names {
		hint, valid := hints.Table(name)
		grids, found := hintGrids(name, doc.Nodes, keys)
		if !found {
			unmatched = append(unmatched, name)
		}
		if !valid || !found {
			continue
		}
		for _, grid := range grids {
			applyHint(grid, hint)
			if !seen[grid] {
				seen[grid] = true
				mutated = append(mutated, grid)
			}
		}
	}
	return unmatched, mutated
}

// Position splits "fig:wspd#2" into the float's key and the table's position in it (1-based); a key
// without a position has 0.
func Position(key string) (string, int) {
	cut := strings.LastIndexByte(key, '#')
	if cut < 0 {
		return key, 0
	}
	num, err := strconv.Atoi(key[cut+1:])
	if err != nil || num < 1 {
		return key, 0
	}
	return key[:cut], num
}

// hintGrids are the grids a hint key names: every grid of the table float a plain key names, or the
// grid at the key's position in the first float (table floats before figure floats) that has one.
func hintGrids(name string, nodes map[string]*HintNode, keys map[string][]string) ([]*Grid, bool) {
	base, at := Position(name)
	if at == 0 {
		for _, floatID := range keys[name] {
			if node := nodes[floatID]; node != nil && node.Type == "table_float" {
				return floatGrids(nodes, floatID), true
			}
		}
		return nil, false
	}
	for _, floatID := range keys[base] {
		tables := floatOrderedGrids(nodes, floatID)
		if at > len(tables) {
			continue
		}
		if tables[at-1] != nil {
			return []*Grid{tables[at-1]}, true
		}
	}
	return nil, false
}

// floatOrderedGrids collects every table grid inside floatID in reading order (including nested grids).
func floatOrderedGrids(nodes map[string]*HintNode, floatID string) []*Grid {
	grids := []*Grid{}
	var visit func(id string)
	visit = func(id string) {
		node := nodes[id]
		if node == nil {
			return
		}
		grids = append(grids, spanOrderedGrids(node.Content)...)
		for _, child := range node.Children {
			visit(child)
		}
	}
	visit(floatID)
	return grids
}

func spanOrderedGrids(content []HintSpan) []*Grid {
	grids := []*Grid{}
	for _, span := range content {
		if span.Type != "table_grid" {
			continue
		}
		grids = append(grids, span.Grid)
		if span.Grid != nil {
			grids = append(grids, nestedCellGrids(span.Grid)...)
		}
	}
	return grids
}

func nestedCellGrids(grid *Grid) []*Grid {
	grids := []*Grid{}
	for _, cell := range grid.Cells {
		for _, span := range cell.Content {
			if span.Type != "table_grid" {
				continue
			}
			grids = append(grids, span.Grid)
			if span.Grid != nil {
				grids = append(grids, nestedCellGrids(span.Grid)...)
			}
		}
	}
	return grids
}

// applyHint sets a grid's author keys: the first N rows (columns) the hint names, as many as it has.
func applyHint(grid *Grid, hint authorhints.TableHint) {
	if hint.Rows != nil {
		indices := firstIndices(*hint.Rows, grid.RowCount)
		grid.AuthorHeaderRows = indices
		grid.RawAuthorHeaderRows = headerIndexRecord(indices)
		grid.HasAuthorHeaderRows = true
	}
	if hint.Columns != nil {
		indices := firstIndices(*hint.Columns, grid.ColumnCount)
		grid.AuthorHeaderColumns = indices
		grid.RawAuthorHeaderColumns = headerIndexRecord(indices)
		grid.HasAuthorHeaderColumns = true
	}
}

func firstIndices(count int, limit int64) []int64 {
	indices := make([]int64, max(0, min(int64(count), limit)))
	for i := range indices {
		indices[i] = int64(i)
	}
	return indices
}

// isFloat is a node type that holds tables a hint can name.
func isFloat(node *HintNode) bool {
	return node != nil && (node.Type == "table_float" || node.Type == "figure_float")
}

// floatNodes maps every node inside a table or figure float to its innermost float, the floats
// themselves included.
func floatNodes(nodes map[string]*HintNode) map[string]string {
	owners := map[string]string{}
	var walk func(id, floatID string)
	walk = func(id, floatID string) {
		node := nodes[id]
		if node == nil {
			return
		}
		if isFloat(node) {
			floatID = id
		}
		owners[id] = floatID
		for _, child := range node.Children {
			walk(child, floatID)
		}
	}
	for id, node := range nodes {
		if isFloat(node) {
			walk(id, id)
		}
	}
	return owners
}

// floatKeys are the keys that name each float: the labels whose target lies in it, their numbers, and
// the number its caption prints.
func floatKeys(doc *HintDocument, owners map[string]string) map[string][]string {
	keys := map[string][]string{}
	add := func(name, floatID string) {
		if slices.Contains(keys[name], floatID) {
			return
		}
		keys[name] = append(keys[name], floatID)
	}
	ids := make([]string, 0, len(owners))
	for id := range owners {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if owners[id] == id {
			if num := captionNumber(doc.Nodes, id); num != "" {
				add(num, id)
			}
		}
	}
	labelNames := make([]string, 0, len(doc.Labels))
	for label := range doc.Labels {
		labelNames = append(labelNames, label)
	}
	sort.Strings(labelNames)
	for _, label := range labelNames {
		entry := doc.Labels[label]
		floatID, ok := owners[entry.Target]
		if !ok {
			continue
		}
		add(label, floatID)
		if entry.Number != "" {
			add(entry.Number, floatID)
		}
	}
	for name, floats := range keys {
		sort.SliceStable(floats, func(i, j int) bool {
			left, right := doc.Nodes[floats[i]], doc.Nodes[floats[j]]
			return left != nil && left.Type == "table_float" && (right == nil || right.Type != "table_float")
		})
		keys[name] = floats
	}
	return keys
}

// captionText is how a caption's text begins: "Table 3: …", "Tab. A.1. …", "TABLE IV …".
var captionText = regexp.MustCompile(`^\s*\p{L}+\.?[\s\x{a0}]+([A-Z]?[0-9]+(?:\.[0-9]+)*|[A-Z]\.[0-9]+(?:\.[0-9]+)*|[IVXLC]+)(?:[:.\s\x{a0}]|$)`)

// captionNumber is the number a float's caption prints after its name, "" without one.
func captionNumber(nodes map[string]*HintNode, floatID string) string {
	node := nodes[floatID]
	if node == nil {
		return ""
	}
	for _, child := range node.Children {
		caption := nodes[child]
		if caption == nil || caption.Type != "float_caption" {
			continue
		}
		if match := captionText.FindStringSubmatch(leadingText(nodes, caption)); match != nil {
			return match[1]
		}
		return ""
	}
	return ""
}

// leadingText is the text of a node's first paragraph with text: its text spans up to the first
// span of another kind.
func leadingText(nodes map[string]*HintNode, node *HintNode) string {
	var text strings.Builder
	for _, span := range node.Content {
		if span.Type != "text" {
			break
		}
		text.WriteString(span.Text)
	}
	if text.Len() > 0 {
		return text.String()
	}
	for _, child := range node.Children {
		if inner := nodes[child]; inner != nil {
			if found := leadingText(nodes, inner); found != "" {
				return found
			}
		}
	}
	return ""
}

// floatGrids are the grids of the table_grid spans in a float's own nodes (not those of a float
// nested in it, nor tables nested in cells).
func floatGrids(nodes map[string]*HintNode, floatID string) []*Grid {
	grids := []*Grid{}
	var walk func(id string)
	walk = func(id string) {
		node := nodes[id]
		if node == nil || (id != floatID && node.Type == "table_float") {
			return
		}
		for _, span := range node.Content {
			if span.Type == "table_grid" && span.Grid != nil {
				grids = append(grids, span.Grid)
			}
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(floatID)
	return grids
}
