package reading

import "fmt"

// PageShadow counts the printed page numbers (\thepage typeset as the page ships) against the legacy reading of them
// (legacyPrintedPages: \thepage expanded as \label writes it). Since the page-number switch the printed number is the
// one used (PrintedPages: the EPUB page list, \pageref); every disagreement is a collector.printed_page_number
// diagnostic.
type PageShadow struct{ Shadow }

// ShadowPageNumbersTyped compares every shipped page's printed number with its page record (type number). A page without one
// (or a stream whose page records prove nothing) is unread. It reports false for a stream without printed-0.1.
func ShadowPageNumbersTyped(input *StreamInput) (PageShadow, bool) {
	if input == nil {
		return PageShadow{}, false
	}
	facts, ok := printedFacts(input.Header.Printed01, input.Diagnostics, "page_number")
	if !ok {
		return PageShadow{}, false
	}
	pages := legacyPrintedPagesTyped(input.PageNumbers)
	var shadow PageShadow
	for _, fact := range facts {
		if fact.Printed == nil || !fact.Printed.Observed {
			shadow.Unobserved++
			continue
		}
		page, _ := fact.Entity.(int64)
		shadow.countFact(fmt.Sprintf("page %d", page), pages[page], fact.Printed.Text)
	}
	return shadow, true
}

// Message is the page number shadow's text.
func (s PageShadow) Message() string {
	return "printed page numbers (used) against the expanded \\thepage (legacy): " + factCounts(s.Shadow)
}
