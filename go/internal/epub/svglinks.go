package epub

import (
	"regexp"
	"strings"
)

// A drawing the package carries as a file (shown as an img) may hold a citation link: an
// <a> around its label text, naming a bibliography entry in a content document. In the
// package the href must name that document, or epubcheck refuses a fragment that resolves
// nowhere. Inline drawings keep their href (the split already rewrites those).

var svgAnchorHref = regexp.MustCompile(`(<a\b[^>]*?\bhref\s*=\s*['"])#([^'"]+)(['"])`)

// rewriteSVGLinks points each <a> of an SVG file at the content document holding its
// target, relative to the file's own directory in the package.
func rewriteSVGLinks(data []byte, relative string, documents []contentDocument, owner map[string]int) []byte {
	up := strings.Repeat("../", strings.Count(relative, "/"))
	return svgAnchorHref.ReplaceAllFunc(data, func(match []byte) []byte {
		parts := svgAnchorHref.FindSubmatch(match)
		at, known := owner[string(parts[2])]
		if !known {
			return match
		}
		rewritten := string(parts[1]) + up + documents[at].name + "#" + string(parts[2]) + string(parts[3])
		return []byte(rewritten)
	})
}
