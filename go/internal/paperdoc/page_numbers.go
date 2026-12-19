package paperdoc

import (
	"maps"
	"regexp"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/fold"
)

// unresolvedPageNumber matches the placeholder a probe typesets for an unresolved reference.
var unresolvedPageNumber = regexp.MustCompile(`\A\[[^\[\]\s]*[A-Za-z]{3}[^\[\]\s]*\]\z`)

func clonePageNumbers(pages map[int64]string) map[int64]string {
	if len(pages) == 0 {
		return nil
	}
	return maps.Clone(pages)
}

func pageNumbersFromMap(m map[string]any) (map[int64]string, bool) {
	if len(m) == 0 {
		return nil, false
	}
	pages := make(map[int64]string, len(m))
	for key, raw := range m {
		page, err := strconv.ParseInt(key, 10, 64)
		if err != nil || page < 1 || strconv.FormatInt(page, 10) != key {
			return nil, false
		}
		printed, ok := raw.(string)
		if !ok {
			return nil, false
		}
		pages[page] = printed
	}
	return pages, true
}

func pageNumbersToMap(pages map[int64]string) map[string]any {
	out := make(map[string]any, len(pages))
	for page, printed := range pages {
		out[strconv.FormatInt(page, 10)] = printed
	}
	return out
}

// decodePageNumbers reads each shipped page's printed number from typed_records (kind "page",
// type "number") overlaid with observed printed_fact diagnostics of role "page_number",
// matching reading.PrintedPagesTyped. Returns nil when no valid page numbers are present.
func decodePageNumbers(typedRows, diagRows []map[string]any) map[int64]string {
	pages := map[int64]string{}
	for _, row := range typedRows {
		if row["kind"] != "page" || row["type"] != "number" {
			continue
		}
		page := readGeomInt(row["page"])
		printed, isText := row["printed"].(string)
		if page == nil || *page < 1 || !isText {
			return nil
		}
		if _, seen := pages[*page]; seen {
			return nil
		}
		pages[*page] = printed
	}
	if len(pages) == 0 {
		return nil
	}
	overlayPrintedPageFacts(pages, diagRows)
	return pages
}

func overlayPrintedPageFacts(pages map[int64]string, diagRows []map[string]any) {
	seen := map[int64]bool{}
	for _, row := range diagRows {
		if row["code"] != "printed_fact" || row["role"] != "page_number" {
			continue
		}
		page := readEntityPage(row["entity"])
		if page == nil || seen[*page] {
			continue
		}
		if _, shipped := pages[*page]; !shipped {
			continue
		}
		printed, ok := row["printed"].(map[string]any)
		if !ok {
			continue
		}
		if value, observed := observedPageNumber(printed); observed {
			seen[*page] = true
			pages[*page] = value
		}
	}
}

func readEntityPage(raw any) *int64 {
	if page := readGeomInt(raw); page != nil {
		return page
	}
	key, ok := raw.(string)
	if !ok {
		return nil
	}
	page, err := strconv.ParseInt(key, 10, 64)
	if err != nil || page < 1 {
		return nil
	}
	return new(page)
}

func observedPageNumber(printed map[string]any) (string, bool) {
	if unobs, _ := printed["unobserved"].(string); unobs == "unnumbered" {
		return "", true
	}
	raw, ok := printed["text"].(string)
	if !ok || unresolvedPageNumber.MatchString(strings.TrimSpace(raw)) {
		return "", false
	}
	return fold.PrintedText(raw), true
}
