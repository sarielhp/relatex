package accessibility

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The structural checks of the page's landmarks, named groups and visual rules (decision 095),
// read from the page as written.

var (
	groupOpener    = regexp.MustCompile(`<div\b[^>]*\bdata-structure="(?:theorem|proof)"[^>]*>`)
	groupNamed     = regexp.MustCompile(`\brole="group"[^>]*\baria-label(?:ledby)?="[^"]+"`)
	skipLinkOpener = regexp.MustCompile(`(?s)<body>\s*<a class="skip-link" href="#` + htmlkit.MainID + `"( lang="en")?>[^<]+</a>`)
	headerElement  = regexp.MustCompile(`(?s)<body>\s*<a class="skip-link"[^>]*>[^<]*</a>\s*<header( lang="en")?>(.*?)</header>`)
	contentsNav    = regexp.MustCompile(`<nav id="` + htmlkit.ContentsID + `"`)
	mainElement    = regexp.MustCompile(`<main id="` + htmlkit.MainID + `"(?: tabindex="-1")?>`)
	bibliography   = regexp.MustCompile(`<section\b[^>]*\brole="doc-bibliography"[^>]*\baria-labelledby="[^"]+"`)
	bibRun         = regexp.MustCompile(`<div\b[^>]*\brole="doc-bibliography"[^>]*\baria-label="References"`)
	styleElement   = regexp.MustCompile(`(?s)<style>(.*?)</style>`)
)

// landmarkItems: the page's landmarks. Every page opens with the skip link to main (WCAG 2.4.1).
// On an accessibility conversion's page the banner (a header right after the skip link) holds the
// status notice and, when the page has contents, the link to them; a standard page omits the
// status notice, so its banner is the contents link and is required only when the page has contents.
// main is the skip link's target; the bibliography the document's citations place in a section of
// its own is a doc-bibliography landmark named by its heading.
func landmarkItems(doc *paperdoc.Document, page []byte, accessible bool) []Item {
	text := string(page)
	items := bannerItems(text, accessible)
	if !mainElement.MatchString(text) {
		items = append(items, Item{Kind: ItemLandmark, Landmark: "main"})
	}
	switch {
	case htmlkit.BibliographySectionOf(doc) != "":
		if !bibliography.MatchString(text) {
			items = append(items, Item{Kind: ItemLandmark, Landmark: "doc-bibliography"})
		}
	case htmlkit.EnglishOf(doc):
		if _, _, _, found := htmlkit.BibliographyRunOf(doc); found && !bibRun.MatchString(text) {
			items = append(items, Item{Kind: ItemLandmark, Landmark: "doc-bibliography"})
		}
	}
	return items
}

// bannerItems: the skip link and banner's gaps (landmarkItems).
func bannerItems(text string, accessible bool) []Item {
	contents := contentsNav.MatchString(text)
	skip := skipLinkOpener.FindStringSubmatch(text)
	if skip == nil {
		return []Item{{Kind: ItemLandmark, Landmark: "banner"}}
	}
	banner := headerElement.FindStringSubmatch(text)
	// Generated controls either inherit English together or both declare it.
	if banner != nil && skip[1] != banner[1] {
		return []Item{{Kind: ItemLandmark, Landmark: "banner"}}
	}
	if !accessible {
		switch {
		case contents && banner == nil:
			return []Item{{Kind: ItemLandmark, Landmark: "banner"}}
		case contents && !strings.Contains(banner[2], `href="#`+htmlkit.ContentsID+`"`):
			return []Item{{Kind: ItemLandmark, Landmark: "banner", Missing: "contents"}}
		}
		return []Item{}
	}
	switch {
	case banner == nil:
		return []Item{{Kind: ItemLandmark, Landmark: "banner"}}
	case !strings.Contains(banner[2], `role="status"`):
		return []Item{{Kind: ItemLandmark, Landmark: "banner", Missing: "status"}}
	case contents && !strings.Contains(banner[2], `href="#`+htmlkit.ContentsID+`"`):
		return []Item{{Kind: ItemLandmark, Landmark: "banner", Missing: "contents"}}
	}
	return []Item{}
}

// groupItems: theorem-like structures and proofs that are not named groups.
func groupItems(page []byte) []Item {
	return unmarkedItems(page, groupOpener, groupNamed)
}

// styleItems: the rules of check (htmlkit.VisualRules) the page's stylesheet lacks.
func styleItems(check string, page []byte) []Item {
	style := ""
	if match := styleElement.FindSubmatch(page); match != nil {
		style = string(match[1])
	}
	items := []Item{}
	for _, rule := range htmlkit.MissingVisualRules(check, style) {
		items = append(items, Item{Kind: ItemStyle, Rule: rule})
	}
	return items
}

// contrastItems: the palette pairs of the page's stylesheet below the contrast WCAG asks.
func contrastItems(page []byte) []Item {
	style := ""
	if match := styleElement.FindSubmatch(page); match != nil {
		style = string(match[1])
	}
	gaps := htmlkit.ContrastGaps(style)
	items := make([]Item, len(gaps))
	for index, entry := range gaps {
		items[index] = Item{Kind: ItemContrast, Contrast: entry}
	}
	return items
}
