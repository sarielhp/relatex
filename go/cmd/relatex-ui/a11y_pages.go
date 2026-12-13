package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	a11yTagRe  = regexp.MustCompile(`<(hr|img|svg)\b[^>]*>`)
	a11yIDRe   = regexp.MustCompile(`(?:^|\s)id\s*=\s*"([^"]*)"`)
	a11yRoleRe = regexp.MustCompile(`(?:^|\s)role\s*=\s*"([^"]*)"`)
	a11yKindRe = regexp.MustCompile(`(?:^|\s)data-kind\s*=\s*"([^"]*)"`)
)

// htmlIndexPath finds the export's index.html: the product dir's own, else html/index.html under
// the output or product dir (see findHTMLDir).
func (a *app) htmlIndexPath() string {
	prod := a.productDir()
	if candidate := filepath.Join(prod, "index.html"); fileExists(candidate) {
		return candidate
	}
	if dir := a.findHTMLDir(a.effectiveOutDir(), prod); dir != "" {
		return filepath.Join(dir, "index.html")
	}
	return ""
}

// imagePages maps each img id, and each inline svg image (data-kind="image": a TikZ or other vector
// figure written into the page), in the export's index.html to its printed PDF page: the page of the
// last doc-pagebreak marker before it, 1 before any marker. Marker ids such as page-3-2 give 3.
func imagePages(htmlPath string) map[string]int {
	pages := map[string]int{}
	data, err := os.ReadFile(htmlPath)
	if err != nil {
		return pages
	}
	current := 1
	for _, match := range a11yTagRe.FindAllStringSubmatch(string(data), -1) {
		current = a11yTagPage(match[0], match[1], current, pages)
	}
	return pages
}

func a11yTagPage(tag, kind string, current int, pages map[string]int) int {
	switch kind {
	case "hr":
		return a11yMarkerPage(tag, current)
	case "img", "svg":
		if id := a11yAttr(a11yIDRe, tag); id != "" && (kind == "img" || a11yAttr(a11yKindRe, tag) == "image") {
			pages[id] = current
		}
	}
	return current
}

func a11yMarkerPage(tag string, current int) int {
	if a11yAttr(a11yRoleRe, tag) != "doc-pagebreak" {
		return current
	}
	if page, ok := pageFromMarkerID(a11yAttr(a11yIDRe, tag)); ok {
		return page
	}
	return current
}

func a11yAttr(re *regexp.Regexp, tag string) string {
	match := re.FindStringSubmatch(tag)
	if match == nil {
		return ""
	}
	return match[1]
}

// pageFromMarkerID takes the first integer after "page-" in a pagebreak id.
func pageFromMarkerID(id string) (int, bool) {
	_, rest, found := strings.Cut(id, "page-")
	if !found {
		return 0, false
	}
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	page, err := strconv.Atoi(rest[:end])
	return page, err == nil && page > 0
}
