package browser

import "slices"

// verifyCloseLines: the paragraphs the page sets right behind the one before them are those the document records so. That no room is
// between them is measured on the page (browser_inventory.js).
func verifyCloseLines(inventory *domSnapshot, nodes map[string]any) {
	shown, recorded := []string{}, []string{}
	for _, value := range inventory.closeLines.list() {
		shown = append(shown, toS(value))
	}
	for id, node := range nodes {
		if asMap(node)["close"] != nil {
			recorded = append(recorded, id)
		}
	}
	slices.Sort(shown)
	slices.Sort(recorded)
	rejectIf(!slices.Equal(shown, recorded), "The page differs in the paragraphs right behind another")
}
