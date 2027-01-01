package accessibility

import (
	"errors"
	stdhtml "html"
	"regexp"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/gaplocate"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The structural checks that read the page as written (decision 088): its formulas' alttext and
// its heading levels, and the tables' header cells by the rule the page follows.

const formulaAttributeText = `\s+([:.\w-]+)\s*=\s*("[^"]*"|'[^']*')`

var (
	// Read complete quoted values from the opening tag. A comparison sign or a
	// string like alttext='x' inside another attribute belongs to that value.
	// The fallback stops malformed input from borrowing a later formula's quote.
	formulaStart     = regexp.MustCompile(`<math(?:` + formulaAttributeText + `)*\s*/?>|<math\s[^<>]*>`)
	formulaAttribute = regexp.MustCompile(`^` + formulaAttributeText)
	mathID           = regexp.MustCompile(`\bid=(?:"([^"]*)"|'([^']*)')`)
	// headingOpener: a heading element, or a run-in title or the word over the abstract, with role heading (decision 088).
	headingOpener = regexp.MustCompile(`<h([1-6])\b[^>]*>|<(?:span|p)\b[^>]* role="heading" aria-level="([1-6])"[^>]*>`)
	titleElement  = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)
)

// titleItems checks WCAG 2.4.2 (Page Titled) unconditionally on every HTML page: a page whose
// <title> is missing, empty, or one of relatex's generic fallback strings ("Reading copy",
// "Untitled document") when frontmatter does not record that title is a gap.
func titleItems(doc *paperdoc.Document, page []byte) []Item {
	match := titleElement.FindSubmatch(page)
	if match == nil {
		return []Item{{Kind: ItemTitle, Problem: "missing"}}
	}
	title := strings.Join(strings.Fields(stdhtml.UnescapeString(string(match[1]))), " ")
	if !figdesc.HasText(title) {
		return []Item{{Kind: ItemTitle, Problem: "empty"}}
	}
	if !htmlkit.HasRealTitle(doc, title) {
		return []Item{{Kind: ItemTitle, Problem: "fallback", Text: title}}
	}
	return []Item{}
}

// formulaItems reports each formula whose alternative has no readable text.
func formulaItems(page []byte) []Item {
	items := []Item{}
	for _, tag := range formulaStart.FindAll(page, -1) {
		id, alt := formulaLabels(tag[len("<math"):])
		if !figdesc.HasText(stdhtml.UnescapeString(alt)) {
			items = append(items, Item{Kind: ItemFormula, IDString: id})
		}
	}
	return items
}

// formulaLabels stops at the first non-attribute, normally the closing angle
// bracket. Keep the first value even when empty, as the browser does.
func formulaLabels(rest []byte) (id, alt string) {
	var haveID, haveAlt bool
	for !haveID || !haveAlt {
		match := formulaAttribute.FindSubmatch(rest)
		if match == nil {
			break
		}
		rest = rest[len(match[0]):]
		value := match[2][1 : len(match[2])-1]
		switch strings.ToLower(string(match[1])) {
		case "id":
			if !haveID {
				id, haveID = string(value), true
			}
		case "alttext":
			if !haveAlt {
				alt, haveAlt = string(value), true
			}
		}
	}
	return id, alt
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

// tablePlace is the table's place in the source. A floated table is placed by its float; a bare
// tabular outside a float has no float to place it, so its place comes from the span's own source
// provenance or, failing that, from looking its first cells' words up in the source map.
func tablePlace(span *paperdoc.Span, w *walk) gaplocate.Place {
	place := w.places.Table(*span.ID)
	if place.File != "" {
		return place
	}
	if file, line := spanSourcePlace(span); file != "" {
		place.File, place.Line = file, line
		return place
	}
	if file, line := w.places.Lookup(tableWords(span)); file != "" {
		place.File, place.Line = file, line
	}
	return place
}

// spanSourcePlace is the first source file and line recorded on span or in its cells.
func spanSourcePlace(span *paperdoc.Span) (string, int) {
	if span == nil {
		return "", 0
	}
	if span.SourceFile != nil && span.SourceLine != nil && *span.SourceFile != "" && *span.SourceLine > 0 {
		return *span.SourceFile, int(*span.SourceLine)
	}
	if file, line := spanSourcePlace(span.Image); file != "" {
		return file, line
	}
	if span.Grid != nil {
		for _, cell := range span.Grid.Cells {
			if cell == nil {
				continue
			}
			for _, content := range cell.Content {
				if file, line := spanSourcePlace(content); file != "" {
					return file, line
				}
			}
		}
	}
	return "", 0
}

// tableWords are a grid's first cells' texts, in reading order.
func tableWords(span *paperdoc.Span) string {
	words := []string{}
	if span.Grid != nil {
		for _, cell := range span.Grid.Cells {
			if cell == nil {
				continue
			}
			for _, content := range cell.Content {
				if content == nil {
					continue
				}
				if text := strings.TrimSpace(spanText(content.Text)); text != "" {
					words = append(words, text)
				}
			}
			if len(words) >= 8 {
				break
			}
		}
	}
	return strings.Join(words[:min(len(words), 8)], " ")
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
			Place: tablePlace(span, w),
			Text:  tableHead(span.Grid),
		})
	}
	return items, headers, nil
}
