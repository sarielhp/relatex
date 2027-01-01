package browser

import (
	"strings"

	"github.com/sarielhp/relatex/internal/links"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// The safety of a page is judged first and by itself: whatever else the browser's check finds, a page that runs a script
// of another's, loads something from outside or leads to an unsafe address is never delivered. A safe page that differs
// from the document is delivered, and the difference is reported (decision 254).

// safetyScript lists what a page runs, loads and leads to. An address in the page or beside it is left out.
const safetyScript = `(() => {
  const all = [...document.querySelectorAll('*')];
  const beside = value => { try { return new URL(value, document.baseURI).origin === location.origin } catch { return false } };
  const leads = e => ['a','area'].includes(e.localName); // a drawing's picture has its address in an href too
  const active = ['iframe','frame','object','embed','applet','base','form','portal'];
  return {
    elements: all.filter(e => active.includes(e.localName) || (e.localName === 'meta' && /refresh/i.test(e.httpEquiv))).map(e => e.localName),
    scripts: all.filter(e => e.localName === 'script').map(e => e.getAttribute('src') || 'in the page'),
    handlers: all.flatMap(e => [...e.attributes].filter(a => /^on/i.test(a.name)).map(a => e.localName + ' ' + a.name)),
    links: all.filter(leads).flatMap(e => [...e.attributes].filter(a => a.localName === 'href' && !beside(a.value)).map(a => a.value)),
    sources: all.flatMap(e => [...e.attributes].filter(a => (['src','poster','data','action','formaction'].includes(a.localName) ||
      (a.localName === 'href' && !leads(e))) && !beside(a.value) && !/^data:(image|font)\//i.test(a.value)).map(a => e.localName + ' ' + a.value)),
    resources: performance.getEntriesByType('resource').map(e => e.name)};
})()`

// unsafePage is a finding that keeps a page from being delivered.
type unsafePage struct{ stagefail.Failure }

// verifySafety refuses an unsafe page; every check after it is about the page's agreement with the document.
func (c *checker) verifySafety() {
	page, _ := c.evaluateJSON(safetyScript).(ojson.Object)
	if finding := unsafeFinding(page); finding != "" {
		panic(unsafePage{stagefail.Failure{Message: "Unsafe page: " + finding}})
	}
}

// unsafeFinding is the first unsafe thing of a page, "" for none. A list that the script did not give is one.
func unsafeFinding(page ojson.Object) string {
	for _, kind := range []struct {
		key, label string
		safe       func(string) bool
	}{
		{"elements", "element", func(string) bool { return false }},
		{"scripts", "script", func(source string) bool { return source == "preview.js" }},
		{"handlers", "event handler", func(string) bool { return false }},
		{"links", "link", safeLink},
		{"sources", "source", func(string) bool { return false }},
		{"resources", "resource", func(address string) bool { return strings.HasPrefix(address, Origin) }},
	} {
		found, listed := page.Get(kind.key).([]any)
		if !listed {
			return "no list of its " + kind.key
		}
		for _, value := range found {
			if text := toS(value); !kind.safe(text) {
				return kind.label + " " + text
			}
		}
	}
	return ""
}

func safeLink(href string) bool {
	reason, err := links.SafeHref(href)
	return err == nil && reason == ""
}
