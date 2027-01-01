package paperdoc

import (
	"fmt"
	"slices"
	"strings"
)

// uncheckedLiteralReason is the reason TeX records for a PDF literal whose paint it cannot bind to a source
// (tex/relatex-graphic-limits.lua), one row per page and paint operator.
const uncheckedLiteralReason = "Unbound native PDF literal has no inspectable original graphic source"

// declareUncheckedDrawings declares the rows of PDF literals once for the document, listing their pages,
// and returns the other rows.
func (b *builder) declareUncheckedDrawings(rows []DegradationRow) []DegradationRow {
	rest, pages, found := []DegradationRow{}, []string{}, false
	for _, row := range rows {
		if row.Code != "unsupported_graphic_source" || toS(row.Reason) != uncheckedLiteralReason {
			rest = append(rest, row)
			continue
		}
		found = true
		if page := toS(row.Page); row.Page != nil && !slices.Contains(pages, page) {
			pages = append(pages, page)
		}
	}
	if !found {
		return rest
	}
	where := "an unknown page"
	switch {
	case len(pages) == 1:
		where = "page " + pages[0]
	case len(pages) > 1:
		where = "pages " + strings.Join(pages, ", ")
	}
	b.diagnostics.Add(degradable["unsupported_graphic_source"], fmt.Sprintf(
		"drawing commands on %s could not be checked: a line, box or circle may be missing; text is kept", where), nil)
	return rest
}
