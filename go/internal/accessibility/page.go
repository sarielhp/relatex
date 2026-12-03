package accessibility

import (
	"errors"
	"regexp"
	"strconv"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The structural checks that read the page as written (decision 088): its formulas' alttext and
// its heading levels, and the tables' header cells by the rule the page follows.

var (
	mathElement = regexp.MustCompile(`<math\b[^>]*>`)
	mathAltText = regexp.MustCompile(`\balttext=(?:"[^"]+"|'[^']+')`)
	mathID      = regexp.MustCompile(`\bid=(?:"([^"]*)"|'([^']*)')`)
	// headingOpener: a heading element, or a run-in title's span with role heading (decision 088 amendment 1).
	headingOpener = regexp.MustCompile(`<h([1-6])\b[^>]*>|<span class="runin-heading" role="heading" aria-level="([1-6])">`)
)

// formulaItems: the page's <math> elements without a text alternative (alttext).
func formulaItems(page []byte) []Item {
	return unmarkedItems(page, mathElement, mathAltText)
}

// unmarkedItems: the tags opener finds in the page that marked does not match, each with its id.
func unmarkedItems(page []byte, opener, marked *regexp.Regexp) []Item {
	items := []Item{}
	for _, tag := range opener.FindAll(page, -1) {
		if marked.Match(tag) {
			continue
		}
		id := ""
		if match := mathID.FindSubmatch(tag); match != nil {
			id = string(match[1]) + string(match[2])
		}
		items = append(items, Item{Kind: ItemFormula, IDString: id})
	}
	return items
}

// headingItems: a heading of the page more than one level below the heading before it. The first
// heading may have any level: a page without a title starts at h2.
func headingItems(page []byte) []Item {
	items := []Item{}
	previous := int64(0)
	for _, match := range headingOpener.FindAllSubmatch(page, -1) {
		level, _ := strconv.ParseInt(string(match[1])+string(match[2]), 10, 64)
		if previous > 0 && level > previous+1 {
			id := ""
			if found := mathID.FindSubmatch(match[0]); found != nil {
				id = string(found[1]) + string(found[2])
			}
			items = append(items, Item{Kind: ItemHeading, IDString: id, Level: level, Previous: previous})
		}
		previous = level
	}
	return items
}

// tableItems: data tables without header cells (column or row headers, decision 131); a layout
// table needs none. A table of one row or one column has no header to relate its data to and is
// presumed a layout (decision 111, as the lint judges it). headers counts the tables with header
// cells by how they are known (tablemodel.HeaderSourceFromRecord) and the presumed layouts: the row's
// provenance.
func tableItems(tables []*paperdoc.Span, w *walk) (items []Item, headers map[string]int64, err error) {
	items, headers = []Item{}, map[string]int64{}
	for _, span := range tables {
		if span.Grid == nil {
			return nil, nil, errors.New(`key not found: "grid"`)
		}
		if gridLayout(span.Grid) {
			continue
		}
		if source := tableHeaderSource(span.Grid, w); source != "" {
			headers[source]++
			continue
		}
		presumed, failure := tablePresumedLayout(span.Grid)
		if failure != nil {
			return nil, nil, failure
		}
		if presumed {
			headers["layout_presumed"]++
			continue
		}
		if span.ID == nil {
			return nil, nil, errors.New("expected a string, got <nil>")
		}
		items = append(items, Item{
			Kind:  ItemTable,
			ID:    copyID(span.ID),
			Cells: int64(len(span.Grid.Cells)),
			Place: w.places.Table(*span.ID),
		})
	}
	return items, headers, nil
}
