package epub

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// NavigationName is the navigation document: table of contents and landmarks.
const NavigationName = "nav.xhtml"

// Only generated labels are English. Contents links and page labels
// retain the book's language or their own explicit language.
func englishLabels(lang string) string {
	base, _, _ := strings.Cut(lang, "-")
	if strings.EqualFold(base, "en") {
		return ""
	}
	return ` lang="en" xml:lang="en"`
}

// navigation is nav.xhtml: the table of contents from the page's own (its headings, each link
// pointing into the content document that holds the heading), and the landmarks: the contents,
// the start of the text, and the bibliography when the document has one; and the page list of
// the print edition when the text marks its pages.
func navigation(p *page, documents []contentDocument, pages []pageEntry, title string) string {
	owner := idOwners(documents)
	var builder strings.Builder
	lang, _ := p.html.Attr("lang")
	builder.WriteString(xmlDeclaration + xhtmlDocType + `<html xmlns="` + xhtmlNamespace + `" xmlns:epub="` + opsNamespace + `"`)
	if lang != "" {
		builder.WriteString(` lang="` + attributeEscaper.Replace(lang) + `" xml:lang="` + attributeEscaper.Replace(lang) + `"`)
	}
	builder.WriteString(`><head><meta charset="utf-8"/><title>` + textEscaper.Replace(title) + `</title>` +
		`<link rel="stylesheet" href="` + StylesheetName + `"/></head><body>`)
	english := englishLabels(lang)
	builder.WriteString(`<nav epub:type="toc" role="doc-toc" id="toc" tabindex="-1"><h1` + english + `>Contents</h1>`)
	serialize(&builder, contentsList(p, documents, owner, title))
	builder.WriteString(`</nav>`)
	builder.WriteString(`<nav epub:type="landmarks" id="landmarks" hidden="hidden"` + english + `><h2>Landmarks</h2><ol>` +
		`<li><a epub:type="toc" href="` + NavigationName + `#toc">Contents</a></li>` +
		`<li><a epub:type="bodymatter" href="` + attributeEscaper.Replace(startOfContent(pages)) + `">Start of content</a></li>`)
	if target := bibliographyTarget(documents, owner); target != "" {
		builder.WriteString(`<li><a epub:type="bibliography" href="` + attributeEscaper.Replace(target) + `">Bibliography</a></li>`)
	}
	builder.WriteString("</ol></nav>")
	writePageList(&builder, pages, english)
	builder.WriteString("</body></html>\n")
	return builder.String()
}

var romanLabel = regexp.MustCompile(`^[ivxlcdm]+$`)

// startOfContent is where the main matter begins: the first page with another number behind those with Roman ones, a book's front matter;
// the first document without them.
func startOfContent(pages []pageEntry) string {
	front := false
	for _, page := range pages {
		if romanLabel.MatchString(page.label) {
			front = true
		} else if front {
			return page.href
		}
	}
	return FirstDocument
}

// writePageList writes the page-list navigation: each page of the print edition, by its label,
// linked to its page-break marker; nothing without marks.
func writePageList(builder *strings.Builder, pages []pageEntry, english string) {
	if len(pages) == 0 {
		return
	}
	builder.WriteString(`<nav epub:type="page-list" role="doc-pagelist" id="page-list" hidden="hidden"><h2` + english + `>Pages</h2><ol>`)
	for _, entry := range pages {
		builder.WriteString(`<li><a href="` + attributeEscaper.Replace(entry.href) + `">` + textEscaper.Replace(entry.label) + `</a></li>`)
	}
	builder.WriteString(`</ol></nav>`)
}

// contentsList is the table of contents as a list: a copy of the page's contents list with its
// links into the package, or one entry for the whole document when the page has none.
func contentsList(p *page, documents []contentDocument, owner map[string]int, title string) *pagetree.Node {
	list := pageContents(documents)
	if list == nil && p != nil {
		list = p.contents
	}
	if list == nil {
		link := &pagetree.Node{Name: "a", Attrs: []pagetree.Attribute{{Name: "href", Value: FirstDocument}}}
		if title == "" {
			title = "Document"
			link.SetAttr("lang", "en")
			link.SetAttr("xml:lang", "en")
		}
		link.Children = []*pagetree.Node{{Text: title}}
		return &pagetree.Node{Name: "ol", Children: []*pagetree.Node{{Name: "li", Children: []*pagetree.Node{link}}}}
	}
	list = pagetree.Clone(list)
	headings := idElements(documents)
	list.Walk(func(n *pagetree.Node) {
		href, ok := n.Attr("href")
		if n.Name != "a" || !ok || !strings.HasPrefix(href, "#") {
			return
		}
		n.SetAttr("href", packageLink(documents, owner, href[1:]))
		if strings.TrimSpace(n.TextContent()) == "" {
			text, lang := fallbackLabel(headings[href[1:]])
			n.Children = []*pagetree.Node{{Text: text}}
			if lang != "" {
				n.SetAttr("lang", lang)
				n.SetAttr("xml:lang", lang)
			}
			// A generic name on an old empty contents link masks the recovered text.
			n.Attrs = slices.DeleteFunc(n.Attrs, func(a pagetree.Attribute) bool {
				return a.Name == "aria-label" && a.Value == "Heading"
			})
		}
	})
	return list
}

// fallbackLabel recovers a missing contents label from the actual heading.
func fallbackLabel(heading *pagetree.Node) (string, string) {
	if heading != nil {
		if text := strings.Join(strings.Fields(heading.HeadingText()), " "); text != "" {
			lang, _ := heading.Attr("lang")
			return text, lang
		}
	}
	return "Untitled section", "en"
}

func packageLink(documents []contentDocument, owner map[string]int, id string) string {
	at, known := owner[id]
	if !known {
		return FirstDocument
	}
	return documents[at].name + "#" + id
}

// pageContents is the list of the page's contents navigation (htmlkit.ContentsID), if any.
func pageContents(documents []contentDocument) *pagetree.Node {
	var list *pagetree.Node
	for _, document := range documents {
		for _, child := range document.body {
			child.Walk(func(n *pagetree.Node) {
				if id, _ := n.Attr("id"); n.Name == "nav" && id == "contents" && list == nil {
					_, list = childNamed(n, "ol")
				}
			})
		}
	}
	return list
}

func idElements(documents []contentDocument) map[string]*pagetree.Node {
	elements := map[string]*pagetree.Node{}
	for _, document := range documents {
		for _, child := range document.body {
			child.Walk(func(n *pagetree.Node) {
				if id, ok := n.Attr("id"); ok {
					elements[id] = n
				}
			})
		}
	}
	return elements
}

// bibliographyTarget is the link to the bibliography: the section that holds the first
// bibliography entry, else the nearest element with an id around it; "" without entries.
func bibliographyTarget(documents []contentDocument, owner map[string]int) string {
	for _, document := range documents {
		for _, child := range document.body {
			if id := entryContainer(child, nil); id != "" {
				return packageLink(documents, owner, id)
			}
		}
	}
	return ""
}

// entryContainer searches n for a bibliography entry, given the elements around n.
func entryContainer(n *pagetree.Node, ancestors []*pagetree.Node) string {
	if n.Name == "" {
		return ""
	}
	path := slices.Concat(ancestors, []*pagetree.Node{n})
	if _, ok := n.Attr("data-bibliography-entry"); ok {
		return containerID(path)
	}
	for _, child := range n.Children {
		if id := entryContainer(child, path); id != "" {
			return id
		}
	}
	return ""
}

func containerID(path []*pagetree.Node) string {
	nearest := ""
	for _, node := range slices.Backward(path) {
		id, ok := node.Attr("id")
		if !ok {
			continue
		}
		if role, _ := node.Attr("role"); node.Name == "section" || role == "doc-bibliography" {
			return id
		}
		if nearest == "" {
			nearest = id
		}
	}
	return nearest
}
