package browser

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// The largest page the checks send to the browser. Measured on the stored exports (2026-11-22): the
// largest single papers are 14.0 MB with 145 065 elements (papers3/0853) and 12.6 MB with 147 114
// (papers6/1048), and they are checked whole; a whole book is 23 to 54 MB with 227 000 to 464 000
// elements (books/0003 to 0007), whose inventory reply alone ran to 193 MB and whose page went to the
// browser as one 72 MB message, and four of them hung (2026-11-22). A book's check pages are at most
// 11 MB and 77 360 elements (books/0007 chapter 11), its published files at most 13.4 MB and 97 957.
// A page over either limit is never loaded: it fails as a declared diagnostic (browser.page_too_large).
const (
	MaxPageBytes    = 16 << 20
	MaxPageElements = 160_000
)

// PageTooLarge is a page over MaxPageBytes or MaxPageElements, refused before the browser.
type PageTooLarge struct {
	Name     string
	Bytes    int
	Elements int
}

func (p *PageTooLarge) Error() string {
	return fmt.Sprintf("the page %s is too large for the browser checks: %d bytes and %d elements (limits %d bytes, %d elements)",
		p.Name, p.Bytes, p.Elements, MaxPageBytes, MaxPageElements)
}

// gatePage refuses a page over the limits, before any browser sees it.
func gatePage(name, html string) error {
	elements := 0
	if len(html) <= MaxPageBytes {
		pagetree.Parse(html).Walk(func(*pagetree.Node) { elements++ })
	}
	if len(html) > MaxPageBytes || elements > MaxPageElements {
		return &PageTooLarge{Name: name, Bytes: len(html), Elements: elements}
	}
	return nil
}
