package browser

import (
	"fmt"
	"maps"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// verifyPanels: the boxes the page draws around blocks are those the document records (panel), around the same blocks, on the same ground,
// in a frame of the same colour, their titles on the same ground. The page's side is measured in browser_inventory.js.
func verifyPanels(inventory *domSnapshot, nodes map[string]any) {
	recorded := map[int64]map[string]any{}
	for _, id := range sortedNodeIDs(nodes) {
		maps.Copy(recorded, panelsOf(asList(asMap(nodes[id])["children"]), nodes))
	}
	shown := inventory.panels.list()
	rejectIf(len(shown) != len(recorded), "The page differs in the number of boxes around blocks")
	for _, panel := range recorded {
		same := func(value any) bool { return canonjson.Equal(value, panel) }
		rejectIf(!slices.ContainsFunc(shown, same), "The page differs in the box around "+fmt.Sprint(panel["blocks"]))
	}
}

func sortedNodeIDs(nodes map[string]any) []string {
	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// panelsOf are the boxes among the children of one node, by number, as the page is to show them.
func panelsOf(children []any, nodes map[string]any) map[int64]map[string]any {
	panels := map[int64]map[string]any{}
	for _, child := range children {
		own, boxed := asMap(nodes[toS(child)])["panel"].(map[string]any)
		if !boxed {
			continue
		}
		number := require[int64](own["number"], "an integer")
		panel := panels[number]
		if panel == nil {
			panel = map[string]any{"blocks": []any{}, "titles": []any{}, "fill": "", "line": "", "sides": own["sides"] == true}
			panels[number] = panel
		}
		panel["blocks"] = append(asList(panel["blocks"]), child)
		fill, _ := own["fill"].(string)
		panel["line"], _ = own["line"].(string)
		if own["title"] == true {
			panel["titles"] = append(asList(panel["titles"]), []any{child, fill})
		}
		if own["title"] != true || len(asList(panel["blocks"])) == len(asList(panel["titles"])) {
			panel["fill"] = fill
		}
	}
	return panels
}
