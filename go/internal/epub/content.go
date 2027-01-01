package epub

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// page is the reading page prepared for the package: no script, its stylesheet taken out into
// style.css, the namespaces of XHTML, MathML and SVG declared.
type page struct {
	html        *pagetree.Node
	head        *pagetree.Node
	body        *pagetree.Node
	contents    *pagetree.Node // cloned <ol> from <nav id="contents">, captured before spine stripping
	style       string
	adjustments Adjustments
	// chosenInks counts the formulas on an author's fill, whose ink the converter chose.
	chosenInks int
}

// StylesheetName is the package's stylesheet, beside the content documents.
const StylesheetName = "style.css"

func preparePage(source string) *page {
	document := pagetree.Parse(source)
	p := &page{}
	for _, child := range document.Children {
		if child.Name == "html" {
			p.html = child
		}
	}
	if p.html == nil {
		fail("EPUB: the page has no <html> element")
	}
	for _, child := range p.html.Children {
		switch child.Name {
		case "head":
			p.head = child
		case "body":
			p.body = child
		}
	}
	if p.head == nil || p.body == nil {
		fail("EPUB: the page has no <head> or <body>")
	}
	sheet := p.takeStyle()
	p.style = epubStylesheet(sheet)
	removeScripts(p.html)
	markGrounds(p.html)
	p.chosenInks = paintLeaves(p.body, authorColours(sheet))
	p.adjustments = conform(p.html)
	declareNamespaces(p.html)
	p.contents = clonePageContents(p.body)
	return p
}

// clonePageContents captures the <ol> inside <nav id="contents"> before splitting strips the
// redundant navigation block from the spine documents (nav.xhtml owns the single TOC).
func clonePageContents(body *pagetree.Node) *pagetree.Node {
	var found *pagetree.Node
	body.Walk(func(n *pagetree.Node) {
		if id, _ := n.Attr("id"); n.Name == "nav" && id == "contents" && found == nil {
			if _, list := childNamed(n, "ol"); list != nil {
				found = pagetree.Clone(list)
			}
		}
	})
	return found
}

var (
	rootRulePattern       = regexp.MustCompile(`(?s):root\s*\{([^}]*)\}`)
	lightThemeRulePattern = regexp.MustCompile(`(?s):root\[data-theme="light"\]\s*\{([^}]*)\}\s*`)
	lightMediaRulePattern = regexp.MustCompile(`(?s)@media\s*\(prefers-color-scheme:\s*light\)\s*\{\s*:root:not\(\[data-theme="dark"\]\)\s*\{[^}]*\}\s*\}\s*`)
	bodyRulePattern       = regexp.MustCompile(`(?s)(^|[\n}])(\s*body\s*\{)([^}]*)(\})`)
	// The rules that paint an author's area fill in a colour chosen by the OS theme: those inside an at-rule, then the others.
	areaFillMediaPattern = regexp.MustCompile(`@media[^{}]*\{[^{}]*\[data-area-fill\]\s*\{[^{}]*\}\s*\}\s*`)
	areaFillRulePattern  = regexp.MustCompile(`(?m)^[^{}\n]*\[data-area-fill\]\s*\{[^{}]*\}\n?`)
	// The widths that count on the free margin of a window: beside the text of a book there may be its next page.
	marginWidthPattern = regexp.MustCompile(`max-width: (?:calc|min)\([^;{}]*\d+vw[^;{}]*\)`)
)

// epubStylesheet leaves the colours to the reader application: no color-scheme, no dark palette,
// and text, links and focus in the reader's own colour. An application that paints its own canvas
// or popup (a footnote dialog) does not follow the page's colour scheme.
func epubStylesheet(css string) string {
	colours := authorColours(css).css()
	css = rewriteRootTheme(css)
	css = bodyRulePattern.ReplaceAllStringFunc(css, func(match string) string {
		parts := bodyRulePattern.FindStringSubmatch(match)
		return parts[1] + parts[2] + readerBodyDecls(parts[3]) + parts[4]
	})
	css = areaFillMediaPattern.ReplaceAllString(css, "")
	css = areaFillRulePattern.ReplaceAllString(css, "")
	css = canvasRulesPattern.ReplaceAllString(css, "")
	css = marginWidthPattern.ReplaceAllString(css, "max-width: 100%")
	return css + colours + readerRules
}

// readerRules end the package's stylesheet. An author's area fill paints in the author's colour, as
// an outline in a cell with text (outlineAreas); the link's target is outlined in the
// text colour; a box laid over the text takes the system's ground and text colours together.
const readerRules = `
[data-area-fill] { color: var(--area-light) !important; }
[data-area-outline] { background: transparent !important; border: 2px solid; box-sizing: border-box; }
:target { outline: 2px dashed currentColor; outline-offset: 4px; }
.skip-link, .preview-card { background: Canvas; color: CanvasText; }
`

// rewriteRootTheme replaces the page's two palettes by one that fits any reader page: the light
// palette's borders (3:1 on white and on near-black), with everything else taken from the reader.
func rewriteRootTheme(css string) string {
	lightMatch := lightThemeRulePattern.FindStringSubmatch(css)
	rootMatch := rootRulePattern.FindStringSubmatch(css)
	if rootMatch == nil {
		return css
	}
	if lightMatch == nil {
		return rootRulePattern.ReplaceAllString(css, ":root {"+inheritCanvas(rootMatch[1])+"}")
	}
	_, otherDecls := splitThemeDecls(rootMatch[1])
	lightVars, _ := splitThemeDecls(lightMatch[1])
	base := inheritCanvas(readerVars(lightVars) + otherDecls)
	css = rootRulePattern.ReplaceAllString(css, ":root {"+base+"}")
	css = lightThemeRulePattern.ReplaceAllString(css, "")
	css = lightMediaRulePattern.ReplaceAllString(css, "")
	return css
}

func splitThemeDecls(decls string) (vars, other string) {
	var varParts, otherParts []string
	for raw := range strings.SplitSeq(decls, ";") {
		decl := strings.TrimSpace(raw)
		if decl == "" {
			continue
		}
		name, _, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		key := strings.TrimSpace(name)
		switch {
		case key == "color-scheme":
		case strings.HasPrefix(key, "--"):
			varParts = append(varParts, " "+decl+";")
		default:
			otherParts = append(otherParts, " "+decl+";")
		}
	}
	return strings.Join(varParts, ""), strings.Join(otherParts, "")
}

// readerVars turns the palette's text colours into the reader's own and drops its backgrounds:
// no fixed text colour reads on every page, and a background without its text colour hides text.
// Figures keep a white ground, since their own ink is fixed.
func readerVars(decls string) string {
	return replaceDecls(decls, map[string]string{
		"--bg": "transparent", "--ink": "inherit",
		"--link": "currentColor", "--muted": "currentColor", "--focus": "currentColor",
		"--card": "transparent", "--target": "transparent",
		"--theorem-bg": "transparent", "--proof-bg": "transparent",
		"--figure-bg": "#fff",
	})
}

func inheritCanvas(decls string) string {
	return replaceDecls(decls, map[string]string{"color-scheme": "", "background": "transparent", "color": "inherit"})
}

func replaceDecls(decls string, overrides map[string]string) string {
	var out []string
	for raw := range strings.SplitSeq(decls, ";") {
		decl := strings.TrimSpace(raw)
		if decl == "" {
			continue
		}
		name, _, ok := strings.Cut(decl, ":")
		if !ok {
			out = append(out, " "+decl+";")
			continue
		}
		key := strings.TrimSpace(name)
		if val, override := overrides[key]; override {
			if val != "" { // an empty override removes the declaration
				out = append(out, " "+key+": "+val+";")
			}
		} else {
			out = append(out, " "+decl+";")
		}
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "") + " "
}

func readerBodyDecls(decls string) string {
	var out []string
	for raw := range strings.SplitSeq(decls, ";") {
		decl := strings.TrimSpace(raw)
		if decl == "" {
			continue
		}
		name, val, ok := strings.Cut(decl, ":")
		if !ok {
			out = append(out, " "+decl+";")
			continue
		}
		key := strings.TrimSpace(name)
		if key == "max-width" {
			continue
		}
		if key == "margin" && strings.Contains(val, "auto") {
			out = append(out, " margin: 0;")
			continue
		}
		out = append(out, " "+decl+";")
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "") + " "
}

// takeStyle removes the head's style elements and the page's security policy (a browser
// setting that reading systems do not use) and returns the stylesheet text.
func (p *page) takeStyle() string {
	var style strings.Builder
	kept := []*pagetree.Node{}
	for _, child := range p.head.Children {
		equiv, _ := child.Attr("http-equiv")
		switch {
		case child.Name == "style":
			style.WriteString(child.TextContent())
		case child.Name == "meta" && strings.EqualFold(equiv, "Content-Security-Policy"):
		case child.Name == "":
		default:
			kept = append(kept, child)
		}
	}
	p.head.Children = slices.Concat(kept, []*pagetree.Node{{Name: "link", Attrs: []pagetree.Attribute{{Name: "rel", Value: "stylesheet"}, {Name: "href", Value: StylesheetName}}}})
	return style.String()
}

// removeScripts drops every script: EPUB content holds none (decision 058). The reference
// previews and the theme switch go with them; links stay plain links.
func removeScripts(n *pagetree.Node) {
	kept := n.Children[:0]
	for _, child := range n.Children {
		if child.Name == "script" || child.Name == "noscript" {
			continue
		}
		removeScripts(child)
		kept = append(kept, child)
	}
	n.Children = kept
}

// declareNamespaces gives the root its XHTML namespaces and each formula and drawing its own.
func declareNamespaces(root *pagetree.Node) {
	root.SetAttr("xmlns", xhtmlNamespace)
	root.SetAttr("xmlns:epub", opsNamespace)
	mirrorLanguage(root)
	root.Walk(func(n *pagetree.Node) {
		switch n.Name {
		case "math":
			n.SetAttr("xmlns", mathNamespace)
		case "svg":
			n.SetAttr("xmlns", svgNamespace)
			if usesXlink(n) {
				n.SetAttr("xmlns:xlink", xlinkNamespace)
			}
		}
	})
}

// XML readers inherit xml:lang across chapter content. Mirror every
// explicit XHTML language change, leaving embedded vocabularies alone.
func mirrorLanguage(n *pagetree.Node) {
	if n.Name == "" || n.Name == "math" || n.Name == "svg" {
		return
	}
	if lang, ok := n.Attr("lang"); ok {
		n.SetAttr("xml:lang", lang)
	}
	for _, child := range n.Children {
		mirrorLanguage(child)
	}
}

func usesXlink(root *pagetree.Node) bool {
	found := false
	root.Walk(func(n *pagetree.Node) {
		for _, a := range n.Attrs {
			found = found || strings.HasPrefix(a.Name, "xlink:")
		}
	})
	return found
}

// title is the text of the head's title element.
func (p *page) title() string {
	for _, child := range p.head.Children {
		if child.Name == "title" {
			return strings.Join(strings.Fields(child.TextContent()), " ")
		}
	}
	return ""
}

// contentDocument is one XHTML file of the package: its name, own title, and the body's children it holds.
type contentDocument struct {
	name  string
	title string
	body  []*pagetree.Node
}

// documentTitle returns the spine document's title: "<section title> — <book title>" when both
// exist and differ, matching split/files.go.
func (p *page) documentTitle(own string) string {
	book := p.title()
	own = strings.Join(strings.Fields(own), " ")
	if own == "" || own == book {
		return book
	}
	if book == "" {
		return own
	}
	return own + " — " + book
}

// xhtml is the document as a file: the page's head (with the document's own title) and the
// document's part of the body.
func (p *page) xhtml(document contentDocument) string {
	var builder strings.Builder
	builder.WriteString(xmlDeclaration + xhtmlDocType + "<html")
	for _, a := range p.html.Attrs {
		builder.WriteString(" " + a.Name + `="` + attributeEscaper.Replace(a.Value) + `"`)
	}
	builder.WriteString(">")
	p.serializeHead(&builder, p.documentTitle(document.title))
	builder.WriteString("<body")
	for _, a := range p.body.Attrs {
		builder.WriteString(" " + a.Name + `="` + attributeEscaper.Replace(a.Value) + `"`)
	}
	builder.WriteString(">")
	for _, child := range document.body {
		serialize(&builder, child)
	}
	builder.WriteString("</body></html>\n")
	return builder.String()
}

func (p *page) serializeHead(builder *strings.Builder, title string) {
	builder.WriteString("<head")
	for _, a := range p.head.Attrs {
		builder.WriteString(" " + a.Name + `="` + attributeEscaper.Replace(stripControls(a.Value)) + `"`)
	}
	builder.WriteString(">")
	for _, child := range p.head.Children {
		if child.Name == "title" {
			builder.WriteString("<title>" + textEscaper.Replace(stripControls(title)) + "</title>")
			continue
		}
		serialize(builder, child)
	}
	builder.WriteString("</head>")
}

// properties are the manifest properties of a content document: mathml when it holds a formula,
// svg when it holds a drawing, remote-resources when it shows a file from the web.
func properties(document contentDocument) []string {
	found := map[string]bool{}
	for _, child := range document.body {
		child.Walk(func(n *pagetree.Node) {
			switch n.Name {
			case "math":
				found["mathml"] = true
			case "svg":
				found["svg"] = true
			}
			if source, ok := n.Attr("src"); ok && isRemote(source) {
				found["remote-resources"] = true
			}
		})
	}
	result := []string{}
	for _, name := range []string{"mathml", "remote-resources", "svg"} {
		if found[name] {
			result = append(result, name)
		}
	}
	return result
}

func isRemote(reference string) bool {
	lower := strings.ToLower(reference)
	return strings.HasPrefix(lower, "http:") || strings.HasPrefix(lower, "https:")
}
