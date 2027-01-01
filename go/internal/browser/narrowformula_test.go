package browser

import (
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
)

// In a narrow window a formula in a sentence scrolls in a box of its own when it is wider than the column. Its signs reach a little out of
// the line, and the box must have room for them: it showed a scroll bar of two pixels at one formula of twenty (papers3/0853). A display and
// a table scroll by themselves, and they do not grow for that room either.
func TestFormulasOfANarrowPageDoNotScrollUpAndDown(t *testing.T) {
	const scrolling = `[...document.querySelectorAll('main [data-kind="math"], main .display_math, main .table-scroll')]
		.filter(box => getComputedStyle(box).overflowX === 'auto' && box.scrollHeight > box.clientHeight)
		.map(box => box.className + ' ' + (box.scrollHeight - box.clientHeight) + ' ' + box.textContent.slice(0, 20))`
	const room = "padding-block: .5rem; margin-block: -.5rem;"
	for _, test := range []struct {
		changes []string
		found   bool
	}{{nil, false}, {[]string{room, ""}, true}} {
		directory, _ := tablePage(t, "testdata/narrow-formulas.json", test.changes...)
		found, _, err := withPage(directory, func(browser *connection) []any {
			browser.goTo(pageURL("index.html"))
			browser.page("Emulation.setDeviceMetricsOverride", ojson.Object{{"width", int64(500)}, {"height", int64(1000)}, {"deviceScaleFactor", int64(1)}, {"mobile", false}})
			return asListVal(ojson.Plain((&checker{browser: browser}).evaluateJSON(scrolling)))
		})
		if err != nil {
			t.Fatal(err)
		}
		if (len(found) > 0) != test.found {
			t.Errorf("without %q: %v scroll", test.changes, found)
		}
	}
}
