package browser

import "slices"

// verifyCitationBacklinks compares the citation anchors with the back links over the whole
// inventory, joined over a book's check pages: anchor ids are unique, every back link names an
// anchor, and each entry's back links name its anchors in document order. The inventory script
// checks the page-local anchor ids and back-link run shapes itself.
func verifyCitationBacklinks(inventory *domSnapshot) {
	anchorIDs, anchorHrefs, expected := map[string]bool{}, map[string]bool{}, map[string][]string{}
	for _, value := range inventory.citationAnchors.list() {
		row := asMap(value)
		id, entry := fetchString(row, "id"), fetchString(row, "entry")
		rejectIf(anchorIDs[id], "Invalid or duplicated citation link anchor")
		anchorIDs[id] = true
		anchorHrefs["#"+id] = true
		expected[entry] = append(expected[entry], "#"+id)
	}
	got := map[string][]string{}
	for _, value := range inventory.citationBacklinks.list() {
		row := asMap(value)
		entry, href := fetchString(row, "entry"), fetchString(row, "href")
		rejectIf(!anchorHrefs[href], "Invalid citation back links")
		got[entry] = append(got[entry], href)
	}
	for entry, hrefs := range expected {
		rejectIf(!slices.Equal(hrefs, got[entry]), "Invalid citation back links")
	}
	for entry := range got {
		_, cited := expected[entry]
		rejectIf(!cited, "Invalid citation back links")
	}
}
