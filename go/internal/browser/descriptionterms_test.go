package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
)

// The term of a description item holds the first spans of the item's first block (decision 214): the inventory reads both as the block's
// content, and the links in either by their place there. A term that is hidden, empty or without its text is refused.
func TestTheTermIsTheBeginningOfItsBlock(t *testing.T) {
	inventory := strings.TrimSuffix(strings.TrimSpace(script(repositoryRoot(t), "browser_inventory.js")), ";")
	item := func(term, body string) string {
		return `<dl><div class="list_item">` + term + `<dd class="description-body">` + body + `</dd></div></dl>`
	}
	const text = `<p id="p" data-block="paragraph"><span data-join-cont data-kind="text"> a text</span> <span data-kind="text"><a href="https://b.example">b</a></span></p>`
	const term = `<dt class="description-term"><span data-kind="text"><a href="https://a.example">Term</a></span></dt>`
	rows := longPage(t, item(term, text), "("+inventory+").blocks", frontmatterScript)
	if got := len(asListVal(asMap(asListVal(rows[0])[0])["content"])); got != 2 {
		t.Errorf("the block has %d texts, want the term with its text, and the link: %v", got, rows[0])
	}
	places := []any{}
	for _, link := range asListVal(asMap(rows[1])["links"]) {
		places = append(places, asMap(link)["block"], asMap(link)["span"])
	}
	if !slices.Equal(places, []any{"p", int64(0), "p", int64(1)}) {
		t.Errorf("the links stand at %v", places)
	}
	for _, page := range []string{
		item(`<dt class="description-term"></dt>`, text),
		item(`<dt class="description-term" aria-hidden="true"><span data-kind="text">Term</span></dt>`, text),
		item(term, `<ul></ul>`),
	} {
		const attempt = `(() => { try { (INVENTORY); return "accepted"; } catch (error) { return error.message; } })()`
		if got := longPage(t, page, strings.Replace(attempt, "INVENTORY", inventory, 1))[0]; got != "Invalid term of a description item" {
			t.Errorf("%v: %s", ojson.Plain(got), page)
		}
	}
}
