package browser

import (
	"slices"

	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// shownNodes are the ids of the document's nodes that the page holds: all but the cells and formulas that stand only in rows of
// a long table the page leaves out (tablemodel.WithoutPagination).
func shownNodes(document paperView) []string {
	nodes := document.nodes()
	inTables, shown := map[string]bool{}, map[string]bool{}
	for _, node := range document.nodeValues() {
		content := asList(node.content.raw)
		if !slices.ContainsFunc(content, func(value any) bool { return asMap(value)["grid"] != nil }) {
			for _, value := range content {
				shown[formulaNode(asMap(value))] = true
			}
			continue
		}
		for _, span := range inline.Deep(content) {
			for _, id := range ownNodes(span) {
				inTables[id] = true
			}
		}
		inline.WalkShown(document.resourceRoot, content, func(span map[string]any, _ bool, _ tablemodel.RowPrint) {
			for _, id := range shownOwnNodes(document, span) {
				shown[id] = true
			}
		})
	}
	return slices.DeleteFunc(sortedKeys(nodes), func(id string) bool { return inTables[id] && !shown[id] })
}

// shownOwnNodes are the ids a span gives to nodes the page holds: of a table, those of the cells in its shown rows.
func shownOwnNodes(document paperView, span map[string]any) []string {
	grid, ok := span["grid"].(map[string]any)
	if !ok || grid["schema_version"] != tablemodel.Version {
		return ownNodes(span)
	}
	layout, _ := readDisplayedLayout(document.resourceRoot, grid)
	ids := []string{}
	for row := range shownRows(layout) {
		for _, cell := range layout.Model.Rows[row] {
			ids = append(ids, cell.ID)
		}
	}
	return ids
}

// ownNodes are the ids a span gives to nodes: a formula's, or those of a table's cells.
func ownNodes(span map[string]any) []string {
	if grid, ok := span["grid"].(map[string]any); ok {
		ids := []string{}
		for _, cell := range asList(grid["cells"]) {
			if id, ok := asMap(cell)["id"].(string); ok {
				ids = append(ids, id)
			}
		}
		return ids
	}
	if id := formulaNode(span); id != "" {
		return []string{id}
	}
	return nil
}

func formulaNode(span map[string]any) string {
	if span["type"] != "math" {
		return ""
	}
	id, _ := span["node"].(string)
	return id
}
