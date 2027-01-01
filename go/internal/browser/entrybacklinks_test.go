package browser

import (
	"strings"
	"testing"
)

// The link back of an entry with several paragraphs stands in the last of them and belongs to the first, which the citation leads to. Before
// the end of the entry, or behind another entry, it is refused.
func TestBacklinksOfAnEntryOfSeveralParagraphs(t *testing.T) {
	const cited = `<p id="p" data-block="paragraph"><a data-citation-link="7" id="cite-7" href="#e1" data-kind="text">1</a></p>`
	const run = `<span data-citation-backlinks><a data-citation-backref role="doc-backlink" href="#cite-7" aria-label="Back to citation">↩</a></span>`
	paragraph := func(id, entry, end string) string {
		return `<p id="` + id + `" data-block="paragraph"><span data-bibliography-entry="` + entry + `" data-kind="text">words</span>` + end + `</p>`
	}
	item := func(paragraphs ...string) string {
		return `<div role="listitem">` + strings.Join(paragraphs, "") + `</div>`
	}
	inventory := strings.TrimSuffix(strings.TrimSpace(script(repositoryRoot(t), "browser_inventory.js")), ";")
	probe := `(() => { try { return JSON.stringify(` + inventory + `); } catch (error) { return error.message; } })()`
	const inside, invalid = "Citation back links inside their entry", "Invalid citation back links"
	for name, test := range map[string]struct{ list, want string }{
		"behind the entry":           {item(paragraph("e1", "1", ""), paragraph("e1b", "1", run)) + item(paragraph("e2", "2", "")), ""},
		"before its address":         {item(paragraph("e1", "1", run), paragraph("e1b", "1", "")), inside},
		"behind the next entry":      {item(paragraph("e1", "1", ""), paragraph("e1b", "1", "")) + item(paragraph("e2", "2", run)), invalid},
		"two entries in one item":    {item(paragraph("e1", "1", ""), paragraph("e2", "2", run)), inside},
		"a paragraph of no entry":    {item(paragraph("e1", "1", ""), paragraph("e1b", "", run)), inside},
		"no item around the entry":   {paragraph("e1", "1", "") + paragraph("e1b", "1", run), invalid},
		"none behind a cited entry":  {item(paragraph("e1", "1", ""), paragraph("e1b", "1", "")), invalid},
		"behind an entry of one row": {item(paragraph("e1", "1", run)), ""},
	} {
		got := longPage(t, cited+`<div role="list">`+test.list+`</div>`, probe)[0].(string)
		if strings.HasPrefix(got, "{") {
			text := got
			got = failure(func() { verifyCitationBacklinks(readDOM(decoded(t, text).Plain())) })
		}
		if got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
