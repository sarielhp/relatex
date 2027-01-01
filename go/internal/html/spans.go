package html

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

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
		mark := ""
		if span.BoxEnd {
			mark = " data-box-end"
		}
		return `<span data-line-break` + mark + ` data-kind="text">` + htmlkit.Escape(mustString(span.Text, "text")) + "<br></span>"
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
	return p.trimLinkSpaces(p.inlineHeaderFormulaName(p.hiddenBullet(html, span), span))
}

// inlineHeaderFormulaName appends a formula's name, clipped, inside an unlinked math span of a table header cell that
// holds text too. A screen reader that moves between cells says the header's text and nothing else, neither MathML nor
// a label. In an English header the name is the formula's words, if it has some, and the formula itself is hidden from
// assistive technology. Any other formula stays exposed beside its linear form (decision 095, amendment 7).
func (p *Paper) inlineHeaderFormulaName(html string, span *paperdoc.Span) string {
	if !p.headerFormulaNames || p.inCitationRun || p.inReferenceRun || p.inWebRun || span.Type != "math" || span.Node == nil {
		return html
	}
	if !strings.HasPrefix(html, "<span") || !strings.HasSuffix(html, "</span>") ||
		strings.Contains(html, "<a ") || strings.Contains(html, `aria-hidden="true"`) {
		return html
	}
	name := ""
	if p.headerFormulaWords && strings.Count(html, "<math") == 1 {
		name = p.formulaSpanWords(span)
	}
	if name != "" {
		html = strings.Replace(html, "<math", `<span aria-hidden="true"><math`, 1)
		html = strings.Replace(html, "</math>", "</math></span>", 1)
	} else if name = p.formulaSpanName(span, p.headerFormulaWords); name == "" {
		return html
	}
	name = p.headerFormulaSpaces[*span.Node].around(name)
	return strings.TrimSuffix(html, "</span>") + p.formulaNameSpan(name, p.headerFormulaWords) + "</span>"
}

// besideSpace is whether a formula's name has a space before and after it.
type besideSpace struct{ before, after bool }

// formulaSpaces are the spaces beside the formulas of a cell. A browser leaves a space that stands alone in its span
// out of what it gives assistive technology ("Valuec sub p"), so the formula's name repeats it. A letter or digit printed right beside the
// formula is no part of its words either: SSIM↑ is "SSIM up arrow".
func formulaSpaces(content []*paperdoc.Span) map[string]besideSpace {
	spaces := map[string]besideSpace{}
	written := slices.DeleteFunc(slices.Clone(content), func(span *paperdoc.Span) bool { return span.Type == "text" && spanText(span) == "" })
	for index, span := range written {
		if span.Type != "math" || span.Node == nil {
			continue
		}
		var beside besideSpace
		if index > 0 {
			last, _ := utf8.DecodeLastRuneInString(spanText(written[index-1]))
			beside.before = unicode.IsSpace(last) || wordRune(last)
		}
		if index+1 < len(written) {
			first, _ := utf8.DecodeRuneInString(spanText(written[index+1]))
			beside.after = unicode.IsSpace(first) || wordRune(first)
		}
		spaces[*span.Node] = beside
	}
	return spaces
}

// wordRune tells that words next to the character would be heard as one with it.
func wordRune(char rune) bool { return unicode.IsLetter(char) || unicode.IsDigit(char) }

// spanText is the text a text span writes, "" for any other span.
func spanText(span *paperdoc.Span) string {
	if span.Type != "text" || span.Text == nil {
		return ""
	}
	return *span.Text
}

func (s besideSpace) around(name string) string {
	if s.before {
		name = " " + name
	}
	if s.after {
		name += " "
	}
	return name
}

func (p *Paper) applySpanStyle(html string, span *paperdoc.Span, color string, colored bool, decoration string) string {
	if span.Style == nil {
		if colored || decoration != "" {
			css := strings.TrimPrefix(decoration, ";")
			if colored {
				css = "color:" + p.inkColor(color) + decoration
			}
			return p.withFormulaSize(html, span, css)
		}
		return p.withFormulaSize(html, span, "")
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
	base, compact := p.runStyle()
	css, err := stylemodel.CompactCSSOf(decoded, base, resolvedFamily, compact)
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
	} else if p.qedFilled {
		mark, shown = "filled", "■"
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
		if p.inReferenceRun {
			return "<span data-kind=\"reference\" data-label=\"" + htmlkit.Escape(mustString(span.Label, "label")) + "\">" +
				htmlkit.Escape(mustString(span.Text, "text")) + "</span>"
		}
		name := ""
		if named := p.referenceName(span, p.previous); named != "" {
			name = " aria-label=\"" + htmlkit.Escape(named) + "\""
		}
		return "<a data-kind=\"reference\" data-label=\"" + htmlkit.Escape(mustString(span.Label, "label")) + "\"" + name + " href=\"#" +
			htmlkit.Escape(mustString(span.Target, "target")) + "\">" + htmlkit.Escape(mustString(span.Text, "text")) + "</a>"
	case "math":
		// A formula wholly inside a \hyperref text is part of its link: the link holds the MathML.
		// Its name is the formula's characters, as an external link's around a formula.
		if span.LinkTarget != nil && p.inReferenceRun {
			return "<span data-reference-label=\"" + htmlkit.Escape(mustString(span.LinkLabel, "link_label")) + "\"" + p.repeatOf(span) +
				" data-kind=\"math\">" + spacedLetters(p.renderMath(mustString(span.Node, "node"))) + "</span>"
		}
		if span.LinkTarget != nil {
			return p.formulaLink(span, spacedLetters(p.renderMath(mustString(span.Node, "node"))))
		}
		id := mustString(span.Node, "node")
		formula, links := p.renderMath(id), ""
		if p.markable {
			formula = mathexport.SetRaisedMark(formula, p.textBeside)
		}
		if span.ExternalLink == nil {
			// Inside an external link a second link cannot be nested.
			links = p.formulaLinks(id, formula)
		}
		return "<span" + p.repeatOf(span) + wideMark(formula) + " data-kind=\"math\">" + formula + links + "</span>"
	}
	stagefail.Fail("Unknown HTML span")
	return ""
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
	source := mustString(node.MathML, "mathml")
	math := mathexport.ParsePaper(source)
	hash := mathexport.MeaningHash(math)
	if !p.repeatCopy {
		math.SetAttribute("id", identifier)
		p.markFormulaPictures(identifier, math, source)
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
	mathexport.SetFrameSizes(math, node.FrameSizes, p.base)
	mathexport.SetInks(math, node.MathColors)
	mathexport.SetGrounds(math, node.MathGrounds)
	mathexport.SetArrayRows(math, node.ArrayRows)
	mathexport.MarkPaperLetters(math, p.sets)
	projected := mathexport.ProjectPageMeanings(math, node.Map(), p.macros, hash, p.meanings, p.mathInk)
	return p.recordFormulaPictureSlots(identifier, projected)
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
	if p.inWebRun {
		if link, piece := p.webPiece(span); piece {
			return p.webPieceSpan(html, span, link)
		}
		return html
	}
	if span.Type == "text" {
		return p.textLinkSpan(span)
	}
	if span.Type != "math" || span.Node == nil {
		return html
	}
	if link := p.externalMathLink(*span.Node); link != nil {
		return p.webFormulaLink(html, link, span)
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
		// Keep silent fragments such as the space following a linked formula
		// as plain text. The neighbouring link already has a name (decision 135).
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
	if len(selected) == 0 {
		return opening + p.citedText(span) + "</span>"
	}
	return opening + builder.String() + htmlkit.Escape(rest) + "</span>"
}

// citationIdentities are the attributes that say which citation a span or link belongs to.
func (p *Paper) citationIdentities(span *paperdoc.Span) []string {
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
		return attributes
	}
	if p.doc.Citations == nil {
		failLookup(rubyInspect("citations"))
	}
	if span.Citation == nil {
		return attributes
	}
	call := findID(fetchList(p.doc.Citations, "calls"), *span.Citation)
	for _, field := range []string{"keys", "targets"} {
		encoded, err := canonjson.Marshal(fetch(call, field))
		if err != nil {
			stagefail.Fail("%v", err)
		}
		attributes = append(attributes, "data-citation-"+field+"=\""+htmlkit.Escape(string(encoded))+"\"")
	}
	return attributes
}

// citationTarget is a citation link's record and its bibliography entry.
func (p *Paper) citationTarget(linkID int64) (link, entry map[string]any) {
	link = findID(fetchList(p.doc.Citations, "links"), linkID)
	return link, findID(fetchList(p.doc.Citations, "entries"), fetch(link, "entry"))
}

// citationHref points at the entry's first block.
func citationHref(entry map[string]any) string {
	return "href=\"#" + htmlkit.Escape(toS(fetchList(entry, "blocks")[0])) + "\""
}

func (p *Paper) citationSpan(html string, span *paperdoc.Span) string {
	if p.inCitationRun {
		return html // the run's link carries them once (citationRunLink)
	}
	attributes := p.citationIdentities(span)
	if len(attributes) == 0 {
		return html
	}
	if span.CitationLink != nil {
		link, entry := p.citationTarget(*span.CitationLink)
		attributes = append(attributes, citationHref(entry))
		if nameless(span) {
			html = spacedLetters(html)
			attributes = append(attributes, p.citationName(html, entry).attributes())
		} else if named := p.labelName(span, link, entry).attributes(); named != "" {
			attributes = append(attributes, named)
		}
		attributes = append(attributes, p.citationPlace(link, span))
		html = strings.Replace(html, "<span ", "<a ", 1)
		if trimmed, ok := strings.CutSuffix(html, "</span>"); ok {
			html = trimmed + "</a>"
		}
	}
	return strings.Replace(html, "data-kind=", strings.Join(attributes, " ")+" data-kind=", 1)
}

// citationPlace is a citation link's one place attribute: the anchor id that is the target of the
// bibliography entry's back link, the continuation mark of a later piece of the link, or the copy
// mark of a repeated copy. The page check refuses a citation link in the text without exactly one.
func (p *Paper) citationPlace(link map[string]any, span *paperdoc.Span) string {
	switch {
	case p.citationRepeated(*span.CitationLink):
		return "data-citation-copy"
	case p.firstCitationPiece(*span.CitationLink) != span:
		return "data-citation-cont"
	}
	return "id=\"cite-" + htmlkit.Escape(toS(fetch(link, "id"))) + "\""
}

// firstCitationPiece is the span that carries a citation link's anchor id: the document's first
// piece of the link, in reading order, among those written as links (contents copies aside). A
// link is one printed link, however many pieces it has (ABB$^{+}$05 is a text, a formula and a
// text) and whatever comes between them (a heading's line break, a paragraph's end). The span
// itself is compared, so a span written twice still yields two ids, which the page check refuses.
func (p *Paper) firstCitationPiece(linkID int64) *paperdoc.Span {
	if p.firstPieces == nil {
		p.firstPieces = map[int64]*paperdoc.Span{}
		copies := p.tocCopyNodes()
		for _, id := range p.doc.BlockOrder {
			if !copies[id] {
				walkCitationPieces(p.node(id).Content, p.recordFirstPiece)
			}
		}
	}
	return p.firstPieces[linkID]
}

// recordFirstPiece keeps the span as its link's first piece when it is written as a link
// (renderSpan passes it to citationSpan) and no earlier piece was.
func (p *Paper) recordFirstPiece(span *paperdoc.Span) {
	switch span.Type {
	case "table_grid", "image", "rule":
		return
	}
	if _, found := p.firstPieces[*span.CitationLink]; !found && !span.LineBreak {
		p.firstPieces[*span.CitationLink] = span
	}
}

// citationRepeated tells whether a citation link is shown only as a repeated copy (a printed
// contents entry or a repeated table row), not a citing place of its own.
func (p *Paper) citationRepeated(linkID int64) bool {
	return p.repeatCopy || p.repeatedCitationLinks()[linkID]
}

// backlinkSlot marks, at the end of a cited entry's block, where its back links are written once
// the page is complete. Page text is escaped, so it cannot hold this comment itself.
func backlinkSlot(block string) string { return "<!--citation-backlinks:" + block + "-->" }

// citingAnchor is a citation link's anchor on the written page; its group is the link id.
var citingAnchor = regexp.MustCompile(`<a [^<>]*?\sid="cite-([^"]*)"`)

// backlinkTargets reads the block each citation link targets (its entry's first block), once.
func (p *Paper) backlinkTargets() map[string]string {
	if p.citedBlocks != nil {
		return p.citedBlocks
	}
	p.citedBlocks, p.entryBlocks = map[string]string{}, map[string]bool{}
	graph := p.doc.Citations
	if graph == nil {
		return p.citedBlocks
	}
	for _, item := range listOf(graph["links"]) {
		link := asMap(item)
		entry := findID(listOf(graph["entries"]), fetch(link, "entry"))
		if blocks := listOf(entry["blocks"]); len(blocks) > 0 {
			block := toS(blocks[0])
			p.citedBlocks[toS(fetch(link, "id"))], p.entryBlocks[block] = block, true
		}
	}
	for _, cited := range p.textCitations() {
		for _, link := range cited {
			block := toS(fetchList(findID(listOf(graph["entries"]), link.entry), "blocks")[0])
			p.citedBlocks[link.anchor], p.entryBlocks[block] = block, true
		}
	}
	return p.citedBlocks
}

// citationSlot is the back-link slot of a block: that of the entry it ends, "" where no citation targets that entry. An entry of several
// paragraphs (its address in one of its own) has its back links behind the last, as after any other entry.
func (p *Paper) citationSlot(identifier string) string {
	p.backlinkTargets()
	entry := identifier
	if _, goesOn := p.entryEnds[identifier]; goesOn {
		return ""
	}
	for first, last := range p.entryEnds {
		if last == identifier {
			entry = first
		}
	}
	if p.entryBlocks[entry] {
		return backlinkSlot(entry)
	}
	return ""
}

// fillCitationBacklinks writes each cited entry's back links into its slot of the finished page:
// one per citing anchor, in the order the anchors are on the page (notes follow the main text,
// whatever the order of the citation graph). An entry with no anchor, cited in copies only, gets
// none; no slot stays.
func (p *Paper) fillCitationBacklinks(page string) string {
	targets := p.backlinkTargets()
	citing := map[string][]string{}
	for _, anchor := range citingAnchor.FindAllStringSubmatch(page, -1) {
		if block, ok := targets[anchor[1]]; ok {
			citing[block] = append(citing[block], anchor[1])
		}
	}
	slots := []string{}
	for _, item := range listOf(p.doc.Citations["entries"]) {
		blocks := listOf(asMap(item)["blocks"])
		if len(blocks) == 0 || !p.entryBlocks[toS(blocks[0])] {
			continue
		}
		block := toS(blocks[0])
		slots = append(slots, backlinkSlot(block), backlinkRun(citing[block], p.entryCalls()[fetchInt(asMap(item), "id")]))
	}
	return strings.NewReplacer(slots...).Replace(page)
}

// backlinkRun is an entry's run of back links to the citing anchors of these links, "" for none. Their names say what the
// entry is called, or a list of the page's links would have one name for all.
func backlinkRun(links []string, entry string) string {
	if len(links) == 0 {
		return ""
	}
	var run strings.Builder
	run.WriteString("<span data-citation-backlinks>")
	for index, link := range links {
		if index > 0 {
			run.WriteString(" ")
		}
		label, text := "Back to citation", "↩"
		if len(links) > 1 {
			label = "Back to citation " + itoa(index+1) + " of " + itoa(len(links))
			text = "↩ " + itoa(index+1)
		}
		run.WriteString(backrefAnchor("citation", "cite-"+link, label+" of reference "+entry, "", text))
	}
	run.WriteString("</span>")
	return run.String()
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
	name := htmlkit.NoteName(p.doc.Nodes[target])
	anchor := "id"
	if p.repeatCopy {
		// Repeated table rows share the original marker's return link.
		anchor = "data-repeat-of"
	}
	return "<a " + anchor + "=\"" + htmlkit.Escape(mustString(span.Callsite, "callsite")) + "\"" + p.noteMarkSize(span) + " data-kind=\"note_reference\" role=\"doc-noteref\" href=\"#" +
		htmlkit.Escape(target) + "\" aria-label=\"" + name + " " + text + "\">" + text + "</a>"
}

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

// imageName is an image's text alternative: ImageAltSpan, except that an undescribed panel of a float with several images also says which panel it is.
func (p *Paper) imageName(span *paperdoc.Span) string {
	label := captionLabel(p.caption, p.doc.Nodes)
	if panel, ok := p.panels[span]; ok && htmlkit.UndescribedSpan(span) {
		return htmlkit.PanelAltSpan(label, panel, p.english())
	}
	return htmlkit.ImageAltSpan(span, label)
}

func (p *Paper) imageSpan(span *paperdoc.Span) string {
	uri := p.figurePath(span)
	widthVal := dimValue(span.WidthSP, span.Extra, "width_sp")
	heightVal := dimValue(span.HeightSP, span.Extra, "height_sp")
	width, height := p.boxLength(widthVal), p.boxLength(heightVal)
	depthSP := any(int64(0))
	if span.DepthSP != nil {
		depthSP = *span.DepthSP
	} else if v, ok := span.Extra["depth_sp"]; ok {
		depthSP = v
	}
	depth := p.boxLength(rubynum.Mul(depthSP, int64(-1)))
	baseline, placement := "", ""
	if span.Placement != nil {
		baseline = ";vertical-align:" + depth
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
	alternative := name + htmlkit.Escape(p.imageName(span)) + "\""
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
	style := "style=\"width:" + width + ";height:" + height + baseline + "\" "
	if inline {
		// The file it shows stays in figs/ (decision 058: originals beside derived forms), named by data-src.
		return "<svg" + picture.PictureAttributes() + " " + identity + "data-src=\"" + htmlkit.Escape(uri) + "\" " + style + alternative + ">" +
			pictureContent(picture) + "</svg>"
	}
	srcset := ""
	if p.figureFile == nil {
		dstW, dstH := shownPixels(widthVal, heightVal, p.inCell && !p.pixelTables, p.base)
		if small := p.smallRasterPath(uri, dstW, dstH); small != "" {
			srcset = "srcset=\"" + htmlkit.Escape(small) + " 1x, " + htmlkit.Escape(uri) + " 1.5x\" "
		}
	}
	return "<img " + identity + "src=\"" + htmlkit.Escape(uri) + "\" " + srcset + style + alternative + "/>"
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
