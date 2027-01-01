package browser

// verifySmallFormulas: a formula marked as set in the smaller size of the words beside it is one the document records so, once, and
// none the document records so stands between words of two sizes without the mark. The size itself is measured on the page
// (browser_inventory.js).
func verifySmallFormulas(inventory *domSnapshot, nodes map[string]any) {
	recorded := func(id string) bool {
		record, known := nodes[id]
		return known && asMap(record)["type"] == "math" && asMap(record)["text_size_sp"] != nil
	}
	seen := map[string]bool{}
	for _, value := range inventory.smallFormulas.list() {
		id := toS(value)
		rejectIf(seen[id] || !recorded(id), "Invalid mark of a smaller formula")
		seen[id] = true
	}
	for _, value := range inventory.betweenSizes.list() {
		rejectIf(recorded(toS(value)), "A smaller formula without its mark")
	}
}
