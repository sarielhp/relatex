package html

import (
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// scriptSpan raises or lowers a rendered span (script "super" or "sub") in place, keeping one
// element per span for browser inventories.
func scriptSpan(html, script string) string {
	kind := strings.Index(html, "data-kind=")
	if kind < 0 {
		return html
	}
	start := strings.LastIndex(html[:kind], "<")
	html = html[:kind] + `data-script="` + script + `" ` + html[kind:]
	if at := strings.Index(html[start:kind], ` style="`); at >= 0 {
		position := start + at + len(` style="`)
		return html[:position] + "vertical-align:" + script + ";" + html[position:]
	}
	return html[:kind] + `style="vertical-align:` + script + `" ` + html[kind:]
}

// renderSpan is PaperHTML#render_span.
func (p *Paper) renderSpan(span *paperdoc.Span) string {
	switch span.Type {
	case "table_grid":
		return p.TableGridSpanTyped(span)
	case "image":
		return p.linkedImage(p.imageSpan(span), span)
	case "rule":
		return p.ruleSpan(span)
	}
	// External link descriptors identify the original span by pointer. Apply
	// vertical alignment after rendering so a script keeps its own links.
	html := p.renderInlineSpan(span)
	if span.Script != nil && (*span.Script == "super" || *span.Script == "sub") {
		return scriptSpan(html, *span.Script)
	}
	return html
}

func (p *Paper) renderInlineSpan(span *paperdoc.Span) string {
	if span.LineBreak {
		// The break between two lines of one heading (decision 126): the space every reader reads,
		// then the line break the PDF shows, in one span the browser inventory reads back.
		return `<span data-line-break data-kind="text">` + htmlkit.Escape(mustString(span.Text, "text")) + "<br></span>"
	}
	var html string
	if span.Type == "note_reference" {
		html = p.noteReferenceSpan(span)
	} else {
		html = p.baseSpan(span)
	}
	html = p.externalLinkSpan(html, span)
	if linked, ok := p.indexLinkSpan(span); ok {
		html = linked
	}
	html = p.citationSpan(html, span)
	if span.ExternalLink != nil {
		html = strings.Replace(html, "data-kind=", "data-external-link-id=\""+htmlkit.Escape(*span.ExternalLink)+"\" data-kind=", 1)
	}
	if span.Lang != nil {
		html = strings.Replace(html, "data-kind=", "lang=\""+htmlkit.Escape(*span.Lang)+"\" data-kind=", 1)
	}
	color, colored := "", span.Color != nil
	if colored {
		color = *span.Color
	}
	html = p.textMarks(html, color)
	// Text-mode \underline and soul's \ul are underlined text (decoration), not a formula; soul's \st
	// is struck-out text.
	decoration := ""
	if span.Decoration != nil {
		if line, decorated := textDecorationLines[*span.Decoration]; decorated {
			decoration = ";text-decoration:" + line
			html = strings.Replace(html, "data-kind=", "data-decoration=\""+htmlkit.Escape(*span.Decoration)+"\" data-kind=", 1)
		}
	}
	if span.Extra["math"] == true {
		html = strings.Replace(html, "data-kind=", "data-math=\"true\" data-kind=", 1)
	}
	html = p.applySpanStyle(html, span, color, colored, decoration)
	return p.inlineHeaderFormulaName(html, span)
}

// inlineHeaderFormulaName appends a clipped text name inside an unlinked math span of a mixed
// table header cell so browsers include the formula in the header's accessible name in reading order.
func (p *Paper) inlineHeaderFormulaName(html string, span *paperdoc.Span) string {
	if !p.headerFormulaNames || span.Type != "math" || span.Node == nil {
		return html
	}
	if !strings.HasPrefix(html, "<span") || !strings.HasSuffix(html, "</span>") ||
		strings.Contains(html, "<a ") || strings.Contains(html, `aria-hidden="true"`) {
		return html
	}
	name := p.formulaSpanName(span)
	if name == "" {
		return html
	}
	return strings.TrimSuffix(html, "</span>") + formulaNameSpan(name) + "</span>"
}

func (p *Paper) applySpanStyle(html string, span *paperdoc.Span, color string, colored bool, decoration string) string {
	if span.Style == nil {
		if colored || decoration != "" {
			css := strings.TrimPrefix(decoration, ";")
			if colored {
				css = "color:" + p.inkColor(color) + decoration
			}
			return strings.Replace(html, "data-kind=", "style=\""+htmlkit.Escape(css)+"\" data-kind=", 1)
		}
		return html
	}
	style := span.Style.Map()
	decoded, ok := stylemodel.DecodeStyle(style)
	if !ok {
		stagefail.Fail("Invalid observed text font")
	}
	font := fontmodel.ForStyle(map[string]any{"fonts": p.doc.Extra["fonts"]}, style)
	resolvedFamily := ""
	if font != nil {
		resolvedFamily = htmlkit.FontFamilyStyle(p.doc, span.Style)
	}
	css, err := stylemodel.CompactCSSOf(decoded, p.sizeBase(), resolvedFamily, !p.inHeading)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	if font != nil {
		css = appendCSS(css, "font-kerning:normal")
		// A linked file is one exact face; named fonts may need the browser's bold or italic.
		if truthy(font["file"]) {
			css = appendCSS(css, "font-synthesis:none")
		}
	}
	if colored {
		css = appendCSS(css, "color:"+p.inkColor(color))
	}
	css = appendCSS(css, strings.TrimPrefix(decoration, ";"))
	encoded, err := canonjson.Marshal(style)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	styleAttr := ""
	if css != "" {
		styleAttr = "style=\"" + htmlkit.Escape(css) + "\" "
	}
	return strings.Replace(html, "data-kind=", "data-text-style=\""+htmlkit.Escape(string(encoded))+"\" "+styleAttr+"data-kind=", 1)
}

func appendCSS(css, decl string) string {
	if decl == "" {
		return css
	}
	if css == "" {
		return decl
	}
	return css + ";" + decl
}

// symbolSpan: a QED mark announces the end of the proof and shows what the author drew (decision 176): the glyphs
// in a browser font, the image named by its alt text (the span then has no aria-label: axe forbids one on a span, and
// the image names the mark), a drawn box as the open square.
func (p *Paper) symbolSpan(span *paperdoc.Span) string {
	if span.Name == nil || *span.Name != "qed" {
		return `<span data-kind="symbol" data-name="qed_open_square" role="img" aria-label="End of proof">□</span>`
	}
	if span.Image != nil {
		return `<span data-kind="symbol" data-name="qed" data-mark="image">` + p.imageSpan(span.Image) + "</span>"
	}
	mark, shown := "drawn", "□"
	if span.Text != nil {
		mark, shown = "text", htmlkit.Escape(*span.Text)
	}
	return `<span data-kind="symbol" data-name="qed" data-mark="` + mark + `" role="img" aria-label="End of proof">` + shown + "</span>"
}

// baseSpan is HTML#render_span.
func (p *Paper) baseSpan(span *paperdoc.Span) string {
	switch span.Type {
	case "text":
		return "<span data-kind=\"text\">" + htmlkit.Escape(mustString(span.Text, "text")) + "</span>"
	case "symbol":
		return p.symbolSpan(span)
	case "reference":
		name := ""
		if named := p.referenceName(span, p.previous); named != "" {
			name = " aria-label=\"" + htmlkit.Escape(named) + "\""
		}
		return "<a data-kind=\"reference\" data-label=\"" + htmlkit.Escape(mustString(span.Label, "label")) + "\"" + name + " href=\"#" +
			htmlkit.Escape(mustString(span.Target, "target")) + "\">" + htmlkit.Escape(mustString(span.Text, "text")) + "</a>"
	case "math":
		// A formula wholly inside a \hyperref text is part of its link: the link holds the MathML.
		// Its name is the formula's characters, as an external link's around a formula.
		if span.LinkTarget != nil {
			formula := spacedLetters(p.renderMath(mustString(span.Node, "node")))
			return "<a data-reference-label=\"" + htmlkit.Escape(mustString(span.LinkLabel, "link_label")) + "\" href=\"#" + htmlkit.Escape(*span.LinkTarget) +
				"\" aria-label=\"" + htmlkit.Escape(linkName(formula, "#"+*span.LinkTarget)) + "\"" + p.repeatOf(span) + " data-kind=\"math\">" + formula + "</a>"
		}
		id := mustString(span.Node, "node")
		formula := p.renderMath(id)
		return "<span" + p.repeatOf(span) + " data-kind=\"math\">" + formula + p.formulaLinks(id, formula) + "</span>"
	}
	stagefail.Fail("Unknown HTML span")
	return ""
}

// A math node's descendants are presentational to some readers. Keep the
// original text in the formula and its keyboard links immediately after it.
func (p *Paper) formulaLinks(id, formula string) string {
	node := p.node(id)
	if len(node.Content) == 0 {
		return ""
	}
	content, _ := node.Map()["content"].([]any)
	var links strings.Builder
	for _, link := range mathexport.CellReferences(mathexport.ParseRaw(formula), content) {
		links.WriteString(`<a data-math-reference="" href="#` + htmlkit.Escape(link.Target) +
			`" aria-label="` + htmlkit.Escape(link.Box) + `">` + htmlkit.Escape(link.Text) + "</a>")
	}
	return links.String()
}

// repeatOf names, on a formula a repeated table row's copy shows without its id (repeatCopy), the
// formula it copies, so the copy reads as the same cell: data-repeat-of="node"; "" elsewhere.
func (p *Paper) repeatOf(span *paperdoc.Span) string {
	if !p.repeatCopy {
		return ""
	}
	return " data-repeat-of=\"" + htmlkit.Escape(mustString(span.Node, "node")) + "\""
}

// renderMath is HTML#render_math: the formula with its id and its rows' ids, projected for
// browsers.
func (p *Paper) renderMath(identifier string) string {
	node := p.node(identifier)
	math := mathexport.ParsePaper(mustString(node.MathML, "mathml"))
	if !p.repeatCopy {
		math.SetAttribute("id", identifier)
	}
	if alt := mathexport.AltText(math); alt != "" {
		math.SetAttribute("alttext", alt)
	}
	for _, child := range node.Children {
		row := p.node(child)
		element := math.Path(mustString(row.MathMLPath, "mathml_path"))
		if element == nil {
			crash("undefined method 'add_attribute' for nil")
		}
		if !p.repeatCopy {
			element.SetAttribute("id", child)
		}
	}
	mathexport.FitToPage(math, p.base)
	return mathexport.ProjectPage(math, node.Map(), p.macros)
}

func (p *Paper) ensureDescriptors() {
	if !p.described {
		p.descriptors, p.described = extlinks.Descriptors(p.root, p.rawDoc(), false), true
	}
	if p.spanLinks != nil {
		return
	}
	p.spanLinks = map[*paperdoc.Span][]map[string]any{}
	p.keyLinks = map[string][]map[string]any{}
	for _, link := range p.descriptors {
		if _, has := link["block"]; !has {
			continue
		}
		span := p.resolveLinkSpan(link)
		p.spanLinks[span] = append(p.spanLinks[span], link)
		if span.ExternalLink != nil {
			p.keyLinks[*span.ExternalLink] = append(p.keyLinks[*span.ExternalLink], link)
		}
	}
}

// imageExternalLinks is spanExternalLinks for a linked image, which a table's run projection rebuilds from the
// run's map (a new span): its links are then found by the span's external link key.
func (p *Paper) imageExternalLinks(span *paperdoc.Span) []map[string]any {
	if found := p.spanExternalLinks(span); len(found) > 0 || span.ExternalLink == nil {
		return found
	}
	return p.keyLinks[*span.ExternalLink]
}

func (p *Paper) resolveLinkSpan(link map[string]any) *paperdoc.Span {
	node := p.node(fetchString(link, "block"))
	position := int(fetchInt(link, "span"))
	if cellID, inCell := link["cell"]; inCell {
		return findCellSpan(node, toS(cellID), position)
	}
	if position < 0 || position >= len(node.Content) {
		failIndex()
	}
	return node.Content[position]
}

func findCellSpan(node *paperdoc.Node, cellName string, position int) *paperdoc.Span {
	for _, span := range node.Content {
		if span.Type != "table_grid" || span.Grid == nil {
			continue
		}
		for _, cell := range span.Grid.Cells {
			if cell.ID == nil || *cell.ID != cellName {
				continue
			}
			if position < 0 || position >= len(cell.Content) {
				failIndex()
			}
			return cell.Content[position]
		}
	}
	stagefail.Fail("External link has no owned table cell")
	return nil
}

func (p *Paper) spanExternalLinks(span *paperdoc.Span) []map[string]any {
	p.ensureDescriptors()
	return p.spanLinks[span]
}

func (p *Paper) externalHref(span *paperdoc.Span) string {
	raw := paperdoc.ExternalHrefDoc(p.doc, span)
	href, ok := raw.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", raw)
	}
	return href
}

func (p *Paper) externalLinkSpan(html string, span *paperdoc.Span) string {
	p.ensureDescriptors()
	if span.Type == "text" {
		return p.textLinkSpan(span)
	}
	if span.Type != "math" || span.Node == nil {
		return html
	}
	if link := p.externalMathLink(*span.Node); link != nil {
		href := fetchString(link, "href")
		html = spacedLetters(html)
		opening := "<a data-external-link=\"" + htmlkit.Escape(toS(fetch(link, "id"))) + "\" href=\"" + htmlkit.Escape(href) +
			"\" rel=\"noopener noreferrer\" aria-label=\"" + htmlkit.Escape(linkName(html, href)) + "\" "
		html = strings.Replace(html, "<span ", opening, 1)
		if trimmed, ok := strings.CutSuffix(html, "</span>"); ok {
			html = trimmed + "</a>"
		}
	}
	return html
}

func (p *Paper) externalMathLink(id string) map[string]any {
	p.ensureDescriptors()
	for _, link := range p.descriptors {
		if canonjson.Equal(link["math_node"], id) {
			return link
		}
	}
	return nil
}

func (p *Paper) textLinkSpan(span *paperdoc.Span) string {
	selected := append([]map[string]any(nil), p.spanExternalLinks(span)...)
	sort.SliceStable(selected, func(a, b int) bool {
		return rubynum.Less(fetch(selected[a], "start"), fetch(selected[b], "start"))
	})
	text := []rune(mustString(span.Text, "text"))
	cursor := 0
	var builder strings.Builder
	for _, link := range selected {
		start := int(fetchInt(link, "start"))
		low := min(cursor, len(text))
		builder.WriteString(htmlkit.Escape(string(text[low:max(min(start, len(text)), low)])))
		linkText := fetchString(link, "text")
		cursor = start + len([]rune(linkText))
		// A link needs a name (WCAG 2.4.4/4.1.2): text that is only spaces names nothing, and
		// the neighbouring anchor with the same href is the named one, so write the space as
		// plain text instead of a nameless anchor (decision 135; the browser check expects it).
		if extlinks.BlankText(linkText) {
			builder.WriteString(htmlkit.Escape(linkText))
			continue
		}
		builder.WriteString("<a data-external-link=\"" + htmlkit.Escape(toS(fetch(link, "id"))) + "\" href=\"" + htmlkit.Escape(fetchString(link, "href")) +
			"\" rel=\"noopener noreferrer\">" + htmlkit.Escape(linkText) + "</a>")
	}
	rest := ""
	if cursor <= len(text) {
		rest = string(text[cursor:])
	}
	opening := "<span data-kind=\"text\">"
	// A glyph with no character but a name (marvosym's Tumbler) shows U+FFFD and is read by name.
	if span.GlyphName != nil {
		opening = "<span role=\"img\" aria-label=\"" + htmlkit.Escape(inline.GlyphLabel(*span.GlyphName)) + "\" data-glyph-name=\"" +
			htmlkit.Escape(*span.GlyphName) + "\" data-kind=\"text\">"
	}
	return opening + builder.String() + htmlkit.Escape(rest) + "</span>"
}

func (p *Paper) citationSpan(html string, span *paperdoc.Span) string {
	attributes := []string{}
	if span.Citation != nil {
		attributes = append(attributes, "data-citation=\""+htmlkit.Escape(toS(*span.Citation))+"\"")
	}
	if span.CitationLink != nil {
		attributes = append(attributes, "data-citation-link=\""+htmlkit.Escape(toS(*span.CitationLink))+"\"")
	}
	if span.BibliographyEntry != nil {
		attributes = append(attributes, "data-bibliography-entry=\""+htmlkit.Escape(toS(*span.BibliographyEntry))+"\"")
	}
	if len(attributes) == 0 {
		return html
	}
	graph := p.doc.Citations
	if graph == nil {
		failLookup(rubyInspect("citations"))
	}
	if span.Citation != nil {
		call := findID(fetchList(graph, "calls"), *span.Citation)
		for _, field := range []string{"keys", "targets"} {
			encoded, err := canonjson.Marshal(fetch(call, field))
			if err != nil {
				stagefail.Fail("%v", err)
			}
			attributes = append(attributes, "data-citation-"+field+"=\""+htmlkit.Escape(string(encoded))+"\"")
		}
	}
	if span.CitationLink != nil {
		link := findID(fetchList(graph, "links"), *span.CitationLink)
		entry := findID(fetchList(graph, "entries"), fetch(link, "entry"))
		attributes = append(attributes, "href=\"#"+htmlkit.Escape(toS(fetchList(entry, "blocks")[0]))+"\"")
		if nameless(span) {
			html = spacedLetters(html)
			attributes = append(attributes, p.citationName(html, entry).attributes())
		} else if named := p.labelName(span, link, entry).attributes(); named != "" {
			attributes = append(attributes, named)
		}
		html = strings.Replace(html, "<span ", "<a ", 1)
		if trimmed, ok := strings.CutSuffix(html, "</span>"); ok {
			html = trimmed + "</a>"
		}
	}
	return strings.Replace(html, "data-kind=", strings.Join(attributes, " ")+" data-kind=", 1)
}

// findID is rows.find { |row| row.fetch('id') == id }; a miss is Ruby's NoMethodError on nil.
func findID(rows []any, id any) map[string]any {
	for _, row := range rows {
		if item := asMap(row); canonjson.Equal(fetch(item, "id"), id) {
			return item
		}
	}
	crash("undefined method 'fetch' for nil")
	return nil
}

func (p *Paper) noteReferenceSpan(span *paperdoc.Span) string {
	text := htmlkit.Escape(mustString(span.Text, "text"))
	target := mustString(span.Target, "target")
	name := noteName(p.doc.Nodes[target])
	anchor := "id"
	if p.repeatCopy {
		// Repeated table rows share the original marker's return link.
		anchor = "data-repeat-of"
	}
	return "<a " + anchor + "=\"" + htmlkit.Escape(mustString(span.Callsite, "callsite")) + "\" data-kind=\"note_reference\" role=\"doc-noteref\" href=\"#" +
		htmlkit.Escape(target) + "\" aria-label=\"" + name + " " + text + "\">" + text + "</a>"
}

// pixels is sp * 96.0 / (65_536 * 72.27) as format('%.6f').
func pixels(sp any) string {
	scaled, ok := rubynum.Mul(sp, 96.0).(float64)
	if !ok {
		crash("pixels: scaled value is not a float")
	}
	return fixed(scaled / (65_536 * texPoints()))
}

func texPoints() float64 { return 72.27 }

func (p *Paper) ruleSpan(span *paperdoc.Span) string {
	color := ""
	if span.Color != nil {
		color = "data-color=\"" + htmlkit.Escape(*span.Color) + "\" "
	}
	if span.MarginLeftSP != nil || span.Extra["margin_left_sp"] != nil {
		color += "data-margin-left-sp=\"" + toS(dimValue(span.MarginLeftSP, span.Extra, "margin_left_sp")) +
			"\" data-margin-right-sp=\"" + toS(dimValue(span.MarginRightSP, span.Extra, "margin_right_sp")) + "\" "
	}
	hidden := ""
	if span.Extra["frame_hidden"] == true {
		hidden = "data-frame-hidden "
	}
	return "<span data-kind=\"rule\" " + hidden + "data-width-sp=\"" + toS(dimValue(span.WidthSP, span.Extra, "width_sp")) +
		"\" data-height-sp=\"" + toS(dimValue(span.HeightSP, span.Extra, "height_sp")) +
		"\" data-depth-sp=\"" + toS(dimValue(span.DepthSP, span.Extra, "depth_sp")) + "\" " + color +
		"style=\"" + htmlkit.RuleCSSSpan(span) + "\"></span>"
}

func (p *Paper) imageSpan(span *paperdoc.Span) string {
	uri := htmlkit.FigurePathSpan(p.figures, p.doc, span)
	widthVal := dimValue(span.WidthSP, span.Extra, "width_sp")
	heightVal := dimValue(span.HeightSP, span.Extra, "height_sp")
	width, height := pixels(widthVal), pixels(heightVal)
	depthSP := any(int64(0))
	if span.DepthSP != nil {
		depthSP = *span.DepthSP
	} else if v, ok := span.Extra["depth_sp"]; ok {
		depthSP = v
	}
	depth := pixels(rubynum.Mul(depthSP, int64(-1)))
	baseline, placement := "", ""
	if span.Placement != nil {
		baseline = ";vertical-align:" + depth + "px"
		encoded, err := canonjson.Marshal(span.Placement)
		if err != nil {
			stagefail.Fail("%v", err)
		}
		placement = "data-depth-sp=\"" + toS(dimValue(span.DepthSP, span.Extra, "depth_sp")) + "\" data-placement=\"" + htmlkit.Escape(string(encoded)) + "\" "
	}
	// Every print needs its own anchor and SVG fragment namespace. Only
	// the original owns the disclosure, which all its copies reference.
	id := mustString(span.ID, "id")
	printed := span
	if p.repeatCopy {
		if p.imageCopies == nil {
			p.imageCopies = map[string]int{}
		}
		p.imageCopies[id]++
		id += "-print-" + itoa(p.imageCopies[id]+1)
		instance := *span
		instance.ID = &id
		printed = &instance
	}
	picture, inline := htmlkit.InlinePictureSpan(p.doc, printed)
	name := "alt=\""
	if inline {
		// An atomic image would hide the drawing's citation links from screen readers.
		name = `role="` + picture.Role() + `" aria-label="`
	}
	alternative := name + htmlkit.Escape(htmlkit.ImageAltSpan(span, captionLabel(p.caption, p.doc.Nodes))) + "\""
	_, described := htmlkit.LongDescriptionSpan(span)
	if htmlkit.UndescribedSpan(span) {
		alternative += " " + htmlkit.UndescribedAttribute + "=\"true\""
	}
	switch {
	case span.Decorative != nil && *span.Decorative:
		alternative = "alt=\"\" role=\"presentation\""
	case span.ExternalLink != nil:
		// A linked image (the ORCID logo) is named by its link.
		alternative = "alt=\"\""
	case described:
		// A long description (decisions 096, 110) is a disclosure after the image's block: the image
		// names the disclosure with aria-details and its text with aria-describedby.
		alternative += " aria-describedby=\"" + htmlkit.Escape(htmlkit.DescriptionIDSpan(span)) + "\" aria-details=\"" + htmlkit.Escape(htmlkit.DetailsIDSpan(span)) + "\""
		if !p.repeatCopy {
			p.longDescriptions = append(p.longDescriptions, span)
		}
	}
	identity := "id=\"" + htmlkit.Escape(id) + "\" data-kind=\"image\" data-asset=\"" + htmlkit.Escape(mustString(span.Asset, "asset")) +
		"\" data-width-sp=\"" + toS(widthVal) + "\" data-height-sp=\"" + toS(heightVal) + "\" " + placement
	style := "style=\"width:" + width + "px;height:" + height + "px" + baseline + "\" "
	if inline {
		// The file it shows stays in figs/ (decision 058: originals beside derived forms), named by data-src.
		return "<svg" + picture.PictureAttributes() + " " + identity + "data-src=\"" + htmlkit.Escape(uri) + "\" " + style + alternative + ">" +
			picture.Content + "</svg>"
	}
	return "<img " + identity + "src=\"" + htmlkit.Escape(uri) + "\" " + style + alternative + "/>"
}

// withLongDescriptions is a block's markup followed by the disclosures of the described images
// it holds (decision 110), outside the block: a paragraph's phrasing content cannot hold one.
func (p *Paper) withLongDescriptions(render func() string) string {
	outer := p.longDescriptions
	p.longDescriptions = nil
	markup := render()
	descriptions := p.longDescriptions
	p.longDescriptions = outer
	if len(descriptions) == 0 {
		return markup
	}
	var block strings.Builder
	block.WriteString(markup)
	for i, span := range descriptions {
		block.WriteString(htmlkit.LongDescriptionHTMLSpan(p.doc, span, *span.LongDescription, i+1, len(descriptions)))
	}
	return block.String()
}

// sizeBase is the size text runs are expressed against: the document's body size as a ratio
// for the reader's own text size, or 0 for TeX pixels inside the pixel-exact table projection.
func (p *Paper) sizeBase() int64 {
	if p.absolute {
		return 0
	}
	return p.base
}

// alignAttribute is the attribute of a paragraph's recorded alignment (decision 116), or nothing.
func alignAttribute(node *paperdoc.Node) string {
	if node != nil && node.Align != nil {
		return " data-align=\"" + htmlkit.Escape(*node.Align) + "\""
	}
	return ""
}

func spanWithText(span *paperdoc.Span, text string) *paperdoc.Span {
	copied := *span
	copied.Text = &text
	return &copied
}
