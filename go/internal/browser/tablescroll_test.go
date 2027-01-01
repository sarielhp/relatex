package browser

import (
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
)

// The scroll box of a table clips at its padding box: every rule must lie inside it with the
// spare for the browser's rounding, at any root text size, and nothing may scroll vertically.
func TestScrollBoxesDoNotClipRules(t *testing.T) {
	const clipped = `((e0) => [...document.querySelectorAll('main .table-scroll')].flatMap(box => {
		const b = box.getBoundingClientRect(), out = box.scrollHeight > box.clientHeight ? ['scrolls vertically'] : [];
		return out.concat([...box.querySelectorAll('[data-rule], [data-rich-rule]')].filter(e => {
			const r = e.getBoundingClientRect();
			return r.left < b.left - e0 || r.top < b.top - e0 || Math.max(r.right, r.left + 1) > b.right + e0 || Math.max(r.bottom, r.top + 1) > b.bottom + e0;
		}).map(e => e.getAttribute('style')))}))(1 / 64)`
	for _, source := range []string{scaledTable, cornerTable, edgeTables} {
		directory, _ := tablePage(t, source)
		results, _, err := withPage(directory, func(browser *connection) []any {
			browser.goTo(pageURL("index.html"))
			check := &checker{browser: browser}
			found := []any{check.evaluateJSON(`document.querySelectorAll('main .table-scroll').length`)}
			for _, size := range []string{"10px", "16px", "32px"} {
				found = append(found, ojson.Plain(check.evaluateJSON(`(document.documentElement.style.fontSize = '`+size+`', `+clipped+`)`)))
			}
			return found
		})
		if err != nil {
			t.Fatal(err)
		}
		if results[0] == int64(0) {
			t.Fatalf("%s has no table", source)
		}
		for _, rules := range results[1:] {
			if list := asListVal(rules); len(list) > 0 {
				t.Errorf("%s: clipped %v", source, list)
			}
		}
	}
}
