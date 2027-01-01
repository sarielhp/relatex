package browser

// verifyRowLinks checks the links to a row of a formula over the whole inventory, joined over a
// book's check pages: each names the focusable display of its row, the row being what the
// inventory reads such a link's target as.
func verifyRowLinks(inventory *domSnapshot) {
	displays := map[[2]string]bool{}
	for _, value := range inventory.rowDisplays.list() {
		row := asMap(value)
		displays[[2]string{fetchString(row, "row"), fetchString(row, "href")}] = true
	}
	for _, value := range inventory.rowLinks.list() {
		link := asMap(value)
		pair := [2]string{fetchString(link, "row"), fetchString(link, "href")}
		rejectIf(!displays[pair], "A row link does not name the row's display")
	}
}
