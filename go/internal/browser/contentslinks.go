package browser

import (
	"slices"
	"strings"
)

// verifyContentsLinks compares the entries of a printed contents list with the headings of the whole inventory, joined over a
// book's check pages: an entry leads to the one heading with its words, or with those before its page number; a chapter's may lack the word
// before its number, and an appendix whose opening prints no letter has it in the list alone, by its order. Entries with the words of n
// headings ("References" of every chapter) are n in each list, and lead to these in order.
// The inventory script checks the shape of the links itself.
func verifyContentsLinks(inventory *domSnapshot) {
	titles, units := map[string][][]string{}, map[string][][]string{}
	letter := 'a'
	for _, value := range inventory.contentsTitles.list() {
		row := asMap(value)
		words, after := fetchString(row, "words"), toS(row["after"])
		if title, ok := strings.CutPrefix(words, "appendix"); ok && title != "" && after == "" {
			after = string(letter) + title
			letter++
		}
		titles[words] = append(titles[words], stringsOf(row["places"]))
		units[after] = append(units[after], stringsOf(row["places"]))
	}
	delete(units, "")
	entries := map[string][]string{} // the links by the words of their headings, in the order of the page
	for _, value := range inventory.contentsLinks.list() {
		row := asMap(value)
		named := ""
		for _, words := range stringsOf(row["words"]) {
			if len(titles[words]) > 0 && len(units[words]) > 0 {
				units[words] = nil
			}
			if len(titles[words])+len(units[words]) > 0 {
				rejectIf(named != "" && named != words, "Invalid link of a contents entry")
				named = words
			}
		}
		rejectIf(named == "", "Invalid link of a contents entry")
		entries[named] = append(entries[named], fetchString(row, "href"))
	}
	for words, links := range entries {
		own := append(titles[words], units[words]...)
		rejectIf(len(links)%len(own) != 0, "Invalid link of a contents entry")
		for index, href := range links {
			rejectIf(!slices.Contains(own[index%len(own)], href), "Invalid link of a contents entry")
		}
	}
}

func stringsOf(value any) []string {
	var found []string
	for _, own := range asListVal(value) {
		found = append(found, toS(own))
	}
	return found
}
