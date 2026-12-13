// Package html is the Go port of relatex's HTML reading copy: HTML and PaperHTML, with
// PaperTableHTML, PaperImages and the presentation side of RichTableLayout, TableSections
// and ClassicTableProjection. A reading aid, with its incomplete qualification visible in
// the artifact.
package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/roles"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// pageStyle is the reading page's stylesheet: the theme of the reader's system (prefers-color-scheme,
// dark when it states none) unless data-theme="light" or "dark" chooses one (the toggle in
// preview.js, or a reader's own choice), both from one set of custom properties.
var pageStyle = `:root { ` + darkTheme + ` font-family: Georgia, serif; color: var(--ink); background: var(--bg); }
:root[data-theme="light"] { ` + lightTheme + ` }
@media (prefers-color-scheme: light) { :root:not([data-theme="dark"]) { ` + lightTheme + ` } }
body { max-width: 110ch; margin: 1rem auto; padding: 0 1rem 2rem; line-height: 1.65; }
.page-links { font-family: system-ui, sans-serif; font-size: .9rem; color: var(--muted); margin: 0 0 1rem; }
nav { font-family: system-ui, sans-serif; border-top: 1px solid var(--rule); margin-top: 2.5rem; padding-top: 1rem; }
nav h2 { font-size: 1.1rem; margin: 0 0 .5rem; }
nav ol { list-style: none; margin: 0; padding: 0; }
` + "nav ol ol { padding-left: 1.5rem; }\n" + //nolint:dupword // CSS descendant selector for nested ordered lists in nav.
	`nav li { margin: .25rem 0; }
dl.description_list, dl.description_list > .list_item { list-style: none; }
dt.description-term { display: none; }
dd.description-body { margin: 0; }
a { color: var(--link); text-underline-offset: .2em; }
h2, h3, h4, h5, h6 { font-size: 1.5em; line-height: 1.3; margin: 2rem 0 .83em; }
h1.title { font-size: 1em; font-weight: normal; margin: 1rem 0; white-space: pre-wrap; }
.title-line:not([data-align]) { text-align: center; }
th { font-weight: inherit; }
.skip-link { position: absolute; left: .5rem; top: -10rem; z-index: 4; font: .9rem system-ui, sans-serif; color: var(--link); background: var(--card); border: 1px solid var(--rule); border-radius: .3rem; padding: .4rem .8rem; }
.skip-link:focus { top: .5rem; }
p { margin: 1rem 0; white-space: pre-wrap; }
p[data-toc-entry] { margin: .3rem 0; }
.theorem, .proof { margin: 1.25rem 0; padding: .6rem 1rem; border-left: .4rem solid var(--theorem); background: var(--theorem-bg); border-radius: 0 .3rem .3rem 0; }
.proof { border-left-color: var(--proof); background: var(--proof-bg); }
.theorem > :first-child, .proof > :first-child, .framed > :first-child { margin-top: 0; }
.theorem > :last-child, .proof > :last-child, .framed > :last-child { margin-bottom: 0; }
.framed { margin: 1.25rem 0; padding: .6rem 1rem; border: 1px solid var(--rule); border-radius: .3rem; }
.proof [data-name="qed_open_square"], .proof [data-name="qed"] { float: right; margin-left: 1rem; font-size: 1.15em; }
[data-align="center"] { text-align: center; }
[data-align="right"] { text-align: right; }
[data-align="center"] > table { margin-left: auto; margin-right: auto; }
[data-align="right"] > table { margin-left: auto; }
[data-frame-hidden] { visibility: hidden; }
[data-frame] { margin-block: 0; padding: 0 3pt; border: 0 solid currentColor; border-width: 0 .4pt; }
[data-frame="first"] { border-top-width: .4pt; }
[data-frame="last"] { border-bottom-width: .4pt; }
[data-frame="box"], [data-frame="shadow"] { position: relative; overflow: hidden; margin-block: .6em; border-width: .4pt; width: fit-content; max-width: 100%; box-sizing: border-box; }
[data-frame="shadow"] { box-shadow: 4pt 4pt 0 currentColor; margin-right: 4pt; }
[data-frame="box"] [data-frame-hidden], [data-frame="shadow"] [data-frame-hidden] { position: absolute !important; top: 0; left: 0; }
.display_math { margin: 1.5rem 0; overflow-x: auto; padding: .25rem; }
.display_math:has(> [data-kind="text"]) > [data-kind="math"] { display: inline-block; width: calc(100% - 5rem); text-align: center; }
.display_math > [data-kind="text"] { display: inline-block; width: 5rem; text-align: right; }
.display_math:has(> [data-kind="math"] > math:not([display="block"])) { display: flex; align-items: center; }
.display_math:has(> [data-kind="math"] > math:not([display="block"])) > [data-kind] { width: auto; flex: none; }
.display_math:has(> [data-kind="math"] > math:not([display="block"])) > [data-kind="math"]:has(> math[display="block"]) { flex: 1; }
math { font-family: ` + mathexport.MathFontFamily + `; }
mpadded { white-space: nowrap; }
` + joinCSS + `img, svg[data-kind="image"] { background: var(--figure-bg); }
svg[data-kind="image"] { font-style: normal; font-weight: normal; font-variant: normal; font-stretch: normal; letter-spacing: normal; word-spacing: normal; text-transform: none; text-decoration: none; }
@keyframes target-fade { 0%, 60% { background: var(--target); } 100% { background: transparent; } }
:target { animation: target-fade 12s ease-out forwards; scroll-margin-top: 2rem; }
.preview-card { position: absolute; z-index: 2; max-width: min(60ch, 100vw - 1rem); max-height: 45vh; overflow: auto; padding: .5rem .75rem; background: var(--card); color: var(--ink); border: 1px solid var(--rule); border-radius: .4rem; box-shadow: 0 .3rem 1rem rgba(0, 0, 0, .35); }
a[data-kind="note_reference"] { vertical-align: .4rem; line-height: 0; }
[data-note-backref] { display: inline-block; min-width: 24px; min-height: 24px; text-align: center; }
.long-description { margin: .25rem 0 .75rem; font-size: .9em; }
.long-description summary { min-height: 24px; color: var(--muted); cursor: pointer; }
.long-description p, .figure-details { margin: .25rem 0 0; }
.preview-card[hidden] { display: none; }
.preview-card > :first-child { margin-top: 0; }
.preview-card > :last-child { margin-bottom: 0; }
.theme-toggle { display: block; margin: .5rem 0 .5rem auto; min-height: 24px; max-width: 100%; font: .8rem system-ui, sans-serif; color: var(--muted); background: var(--card); border: 1px solid var(--rule); border-radius: 1rem; padding: .2rem .7rem; cursor: pointer; }
@media (max-width: 600px) { body { margin-top: .5rem; padding: 0 .75rem 2rem; } }
` + codeCSS + visualStyle

// textPaintColor is PDFTextPaint::COLOR.
const textPaintColor = "rgb(0, 0, 0)"

var floatTypes = []string{"figure_float", "table_float", "float_caption"}

// textDecorationLines is the CSS text-decoration line of each text decoration (decision 134).
var textDecorationLines = map[string]string{"underline": "underline", "strike": "line-through"}

// Paper renders one paper document (PaperHTML).
type Paper struct {
	doc         *paperdoc.Document
	raw         map[string]any
	rawNodes    map[string]any
	descriptors []map[string]any
	described   bool
	spanLinks   map[*paperdoc.Span][]map[string]any
	keyLinks    map[string][]map[string]any // the same links by their span's external link key
	figures     map[string]string
	base        int64  // the body text size in scaled points; text runs are sized relative to it
	root        string // the repository root: where the accent font's license and file are read
	absolute    bool   // inside the pixel-exact table projection, where runs keep their TeX pixel size
	// inlineCaptions are the captions written as div because they sit between their float's blocks.
	inlineCaptions map[string]bool
	// tableNames are the captions that name the tables their float holds, by table_grid id
	// (a11y-804).
	tableNames map[string]string
	// caption is the first caption of the float whose children are being written: an undescribed
	// image's alt is its label, which the image names with aria-describedby.
	caption *paperdoc.Node
	// declaredInks are the inks the page declares as custom properties (inkColor), computed once.
	declaredInks map[string]bool
	// hiddenInks are the inks the author hid (contrast.HiddenOf), computed once; fill is the
	// author's fill behind the span being written (contrast.BehindSpans), "" on the page.
	hiddenInks map[string]bool
	fill       string
	// cellFill is the colortbl fill of the table cell being written (contrast.CellFillOf), or of the
	// cell around its table; "" outside filled cells.
	cellFill string
	// repeatCopy is set while a rich table row a later page sets again (a longtable head or foot,
	// a display row's occurrence past the first) is written: its formulas carry no ids, so each
	// anchor is on the page once, at the row's first print.
	repeatCopy bool
	// headerFormulaNames is set while a mixed (non-formula-only) table header cell is written so each
	// unlinked formula carries a clipped text name in reading order for table-header announcements.
	headerFormulaNames bool
	// backdrops are the fills the PDF paints behind faint text (contrast.Backdrops, decision 113),
	// read once.
	backdrops *contrast.Backdrops
	// indexes is the linked index (decision 084), planned once.
	indexes *indexPlan
	// longDescriptions are the disclosures of the described images written since the block being
	// rendered began; the block's markup is followed by them (decision 110).
	longDescriptions []string
	// headingDepths are the sections around each heading, and title the title's paragraphs
	// (decision 088), both read once.
	headingDepths map[string]int
	title         []string
	// tocEntries are the paragraphs of a printed contents list (tocentries.go), read once.
	tocEntries map[string]bool
	// frameCuts are the rule spans of a rule frame's paragraphs that its border replaces (ruleframe.go).
	frameCuts map[string]map[int]bool
	// printedContents is whether the paper prints its own table of contents (contents.go), read once.
	printedContents *bool
	// runin is the run-in title the next content list opens with (runin.go).
	runin runinTitle
	// bibliography is the bibliography's section (decision 095), found once.
	bibliography *string
	// bibRun is the bibliography's run of entries when no section holds it alone, found once
	// (decision 111); bibID is the wrapper's id.
	bibRun *bibliographyRun
	bibID  string
	// parents is the document's child -> parent map (reference names, decision 111), read once.
	parents map[string]string
	// previous is the text span just before the span being written in its content list; a
	// reference's name is omitted when the sentence already says its kind.
	previous string
	// macros are the paper's kept math macros, read once for the formulas' intent (decision 109).
	macros mathintent.Macros
	// accessible is an accessibility conversion (decision 112): only its page opens with the skip link and
	// the status notice (decision 196, item 12, amendment of 2026-12-12).
	accessible bool
}

// New is PaperHTML.new(document): the document is validated.
func New(root string, document map[string]any) *Paper {
	return newPaper(root, paperdoc.FromMap(document), document)
}

// NewDocument is New on a typed paper document.
func NewDocument(root string, doc *paperdoc.Document) *Paper {
	return newPaper(root, doc, doc.Map())
}

func newPaper(root string, doc *paperdoc.Document, raw map[string]any) *Paper {
	paperdoc.Validate(raw, root)
	planned, _ := figures.Plan(root, raw)
	return &Paper{root: root, doc: doc, raw: raw, rawNodes: fetchMap(raw, "nodes"), figures: planned, base: stylemodel.BaseSize(raw),
		macros: mathintent.MacrosOf(raw)}
}

// Render is PaperHTML.new(document).render. root is the repository root, where the accent font is read.
func Render(document map[string]any, root string) string {
	return New(root, document).Render()
}

// RenderAccessible is Render for an accessibility conversion (decision 112) when accessible is set: the page
// opens with the skip link and the banner's status notice, which a standard conversion's page never carries
// (decision 196, item 12, amendment of 2026-12-12).
func RenderAccessible(document map[string]any, root string, accessible bool) string {
	p := New(root, document)
	p.accessible = accessible
	return p.Render()
}

// RenderDocument is Render on a typed paper document.
func RenderDocument(doc *paperdoc.Document, root string) string {
	return NewDocument(root, doc).Render()
}

// WriteImageFiles is WriteImageFilesDocument on a raw document map.
func WriteImageFiles(root string, document map[string]any, directory string) {
	writeImageFilesMap(root, document, directory)
}

// TableGridSpan is TableGridSpanTyped on a raw span map.
func (p *Paper) TableGridSpan(span map[string]any) string {
	return p.TableGridSpanTyped(paperdoc.SpanFromMap(span))
}

func (p *Paper) rawDoc() map[string]any {
	if p.raw == nil {
		if p.doc != nil {
			p.raw = p.doc.Map()
		} else {
			p.raw = map[string]any{}
		}
	}
	return p.raw
}

func (p *Paper) rawNodesMap() map[string]any {
	if p.rawNodes == nil {
		if p.doc != nil && p.doc.Nodes != nil {
			nodes := make(map[string]any, len(p.doc.Nodes))
			for id, node := range p.doc.Nodes {
				if node != nil {
					nodes[id] = node.Map()
				}
			}
			p.rawNodes = nodes
		} else {
			p.rawNodes = map[string]any{}
		}
	}
	return p.rawNodes
}

func (p *Paper) node(id string) *paperdoc.Node {
	if p.doc == nil {
		failLookup(rubyInspect(id))
	}
	node, ok := p.doc.Nodes[id]
	if !ok || node == nil {
		failLookup(rubyInspect(id))
	}
	return node
}

// previewScriptTag loads the reference previews from preview.js beside the page (WritePreviewScript):
// without the script the links stay plain links, as in the EPUB package.
const previewScriptTag = `<script src="preview.js" defer="defer"></script>`

// Render is PaperHTML#render.
func (p *Paper) Render() string {
	html := "<!DOCTYPE html>\n<html lang=\"" + htmlkit.Escape(htmlkit.DocumentLanguageOf(p.doc)) + "\"><head><meta charset=\"utf-8\"/>\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"/>\n" +
		"<meta http-equiv=\"Content-Security-Policy\" content=\"" + p.contentSecurityPolicy() + "\"/>\n" +
		"<title>Reading copy</title><style>" + p.stylesheet() + "</style>" +
		previewScriptTag + "</head>\n" +
		"<body>" + p.skipLink() + p.pageHeader() + p.contentsAtTop() + "<main id=\"" + htmlkit.MainID + "\">" + p.RenderNode(p.doc.Root) +
		p.afterMainContent() + "</main>" + p.contentsAtEnd() + "</body></html>\n"
	front, ok := p.doc.FrontmatterRecord()
	if !ok {
		return html
	}
	authors, err := canonjson.Marshal(fetch(front, "authors"))
	if err != nil {
		stagefail.Fail("%v", err)
	}
	metadata := "<meta name=\"author\" content=\"" + htmlkit.Escape(string(authors)) + "\"/>"
	if abstract, has := front["abstract"].(string); has {
		metadata += "<meta name=\"description\" content=\"" + htmlkit.Escape(abstract) + "\"/>"
	}
	return strings.Replace(html, "<title>Reading copy</title>", "<title>"+htmlkit.Escape(fetchString(front, "title"))+"</title>"+metadata, 1)
}

const statusNotice = htmlkit.DiagnosticNotice

// skipLink is SkipLink on an accessibility conversion's page, nothing on a standard one.
func (p *Paper) skipLink() string {
	if !p.accessible {
		return ""
	}
	return SkipLink
}

func (p *Paper) contentSecurityPolicy() string {
	// Images are files beside the page (figs/): its origin when served, file: when opened locally.
	policy := "default-src 'none'; img-src data: 'self' file:; style-src 'unsafe-inline'; script-src 'self' file:; base-uri 'none'; form-action 'none'"
	// Linked fonts sit next to the page: its origin when served, file: when opened locally.
	for _, font := range htmlkit.FontItemsOf(p.doc) {
		if truthy(font["file"]) {
			return policy + "; font-src data: 'self' file:;"
		}
	}
	if mathexport.AccentFontUsed(p.rawDoc()) {
		return policy + "; font-src 'self' file:;"
	}
	return policy
}

func truthy(value any) bool { return value != nil && value != false }

func (p *Paper) stylesheet() string {
	return pageStyle + p.blockCSS() + inksCSS(p.doc) + htmlkit.SourceFontsCSSOf(p.doc) + mathexport.AccentFontCSS(p.rawDoc(), p.root) + textPaintCSS(p.doc, p.rawDoc()) + itemMarkerCSS(p.doc) + htmlkit.LinkCSS + mathml.SmallCapsCSS
}

func textPaintCSS(doc *paperdoc.Document, raw map[string]any) string {
	if doc == nil || !truthy(doc.Extra["text_paint"]) {
		return ""
	}
	if err := paintmodel.ValidateText(raw); err != nil {
		panic(err)
	}
	return "main{color:var(--ink)}main a{color:inherit}"
}

func (p *Paper) afterMainContent() string {
	var builder strings.Builder
	for _, id := range p.doc.NoteOrder {
		builder.WriteString(p.RenderNode(id))
	}
	return builder.String()
}

func (p *Paper) children(node *paperdoc.Node) string {
	identifier := node.ID
	parent, first, last, run := p.bibliographyRun()
	var builder strings.Builder
	frames := p.ruleFrames(node.Children)
	sides := frameSides(frames)
	for index, child := range node.Children {
		if run && parent == identifier && index == first {
			builder.WriteString(p.bibliographyOpen())
		}
		builder.WriteString(markFrameSide(p.RenderNode(child), sides[index]))
		if run && parent == identifier && index == last {
			builder.WriteString("</div>")
		}
	}
	return builder.String()
}

var listTags = map[string]string{"unordered_list": "ul", "ordered_list": "ol", "list_item": "li"}

// RenderNode is PaperHTML#render_node: the node's markup, followed by the long descriptions of
// the images it holds that no block inside it placed (decision 110).
func (p *Paper) RenderNode(identifier string) string {
	return p.withLongDescriptions(func() string { return p.renderNode(identifier) })
}

func (p *Paper) renderNode(identifier string) string {
	node := p.node(identifier)
	kind := node.Type
	if slices.Contains(floatTypes, kind) {
		return p.floatNode(node)
	}
	if kind == "description_list" {
		return "<dl id=\"" + identifier + "\" data-structure=\"description_list\" class=\"description_list\"" +
			listStyle(node) + ">" + p.descriptionItems(node) + "</dl>"
	}
	if tag, ok := listTags[kind]; ok {
		return "<" + tag + " id=\"" + identifier + "\" data-structure=\"" + kind + "\" class=\"" + kind +
			"\"" + listStyle(node) + ">" + p.children(node) + "</" + tag + ">"
	}
	if kind == "document_page_total" {
		count := toS(mustInt(node.Count, "count"))
		value := count
		if len(node.Content) > 0 {
			value = p.spans(node.Content)
		}
		return "<aside id=\"" + identifier + "\" data-document-page-total=\"" + count +
			"\" data-source-label=\"TotPages\" data-pdf-sha256=\"" + mustString(node.PDFSHA256, "pdf_sha256") +
			"\" data-source-anchor=\"" + htmlkit.Escape(mustString(node.Anchor, "anchor")) + "\">Source PDF: " + value + " pages.</aside>"
	}
	if slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.Type == "table_grid" }) {
		return "<div id=\"" + identifier + "\" data-block=\"" + kind + "\" class=\"paragraph\"" + alignAttribute(node) + ">" + p.spans(node.Content) + "</div>"
	}
	if kind == "note" {
		return p.noteNode(identifier, node)
	}
	if kind == "code" {
		return p.codeNode(identifier, node)
	}
	return p.plainNode(identifier, node, kind)
}

var blockTags = map[string]string{"heading": "h2", "paragraph": "p", "display_math": "div"}

func (p *Paper) descriptionItems(list *paperdoc.Node) string {
	var builder strings.Builder
	for _, child := range list.Children {
		item := p.node(child)
		if item.Type != "list_item" {
			builder.WriteString(p.renderNode(child))
			continue
		}
		builder.WriteString("<div id=\"" + child + "\" data-structure=\"list_item\" class=\"list_item\"" +
			listStyle(item) + "><dt class=\"description-term\" aria-hidden=\"true\"></dt><dd class=\"description-body\">" +
			p.children(item) + "</dd></div>")
	}
	return builder.String()
}

// plainNode is HTML#render_node.
func (p *Paper) plainNode(identifier string, node *paperdoc.Node, kind string) string {
	if family := BlockFamilyNode(node); family != "" {
		return p.blockNode(identifier, node, family)
	}
	// A container the registry gives a tag (schemas/roles.json) renders generically; section, theorem and proof add
	// their attributes.
	if role, _ := roles.Lookup(kind); role.HTML != "" && role.HTML != roles.Special {
		tag, attributes := role.HTML, ""
		switch kind {
		case "section":
			attributes = p.sectionAttributes(identifier, node)
		case "theorem", "proof":
			attributes = p.groupAttributes(node, kind)
		}
		return "<" + tag + " id=\"" + identifier + "\" data-structure=\"" + kind + "\" class=\"" + kind + "\"" + attributes + ">" +
			p.children(node) + "</" + tag + ">"
	}
	tag, ok := blockTags[kind]
	if !ok {
		failLookup(rubyInspect(kind))
	}
	class, name := kind, ""
	if kind == "paragraph" {
		p.runin = p.runinTitleOf(identifier, node)
	}
	content := p.spans(p.frameRules(identifier, node.Content))
	switch {
	case kind == "heading":
		tag, name = p.headingTag(identifier), headingName(node, content)
	case kind == "paragraph" && identifier == p.titleBlock():
		tag, class = "h1", kind+" title"
		if slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.LineBreak }) {
			class += " title-line"
		}
	case kind == "paragraph" && slices.Contains(p.titleBlocks(), identifier):
		class += " title-line"
	}
	if kind == "paragraph" && p.contentsEntries()[identifier] {
		name += " data-toc-entry"
	}
	name += alignAttribute(node)
	return "<" + tag + " id=\"" + identifier + "\" data-block=\"" + kind + "\" class=\"" + class + "\"" + name + ">" +
		content + "</" + tag + ">"
}

func (p *Paper) noteNode(identifier string, note *paperdoc.Node) string {
	var labels strings.Builder
	for _, label := range note.Labels {
		var content string
		if label.Style != nil {
			text := label.Text
			content = p.renderSpan(&paperdoc.Span{Type: "text", Text: &text, Style: label.Style})
		} else {
			content = htmlkit.Escape(label.Text)
		}
		// A mark set as a formula prints as its mark; the label is the anchor of the formula it owns.
		owned := ""
		if label.Math != nil {
			owned = " id=\"" + *label.Math + "\""
		}
		labels.WriteString("<span data-note-label data-block-target=\"" + label.Block + "\"" + owned + ">" + content + "</span>")
	}
	var links strings.Builder
	for _, callsite := range note.Callsites {
		links.WriteString("<a data-note-backref href=\"#" + callsite.ID +
			"\" aria-label=\"Return to note call\">↩</a>")
	}
	number := mustString(note.Number, "number")
	return "<aside id=\"" + identifier + "\" data-note=\"" + htmlkit.Escape(number) + "\"" + noteRole(number) + ">" +
		"<div data-note-labels>" + labels.String() + "</div>" + p.children(note) + "<div data-note-backlinks>" + links.String() + "</div></aside>"
}

func (p *Paper) floatNode(node *paperdoc.Node) string {
	kind := node.Type
	id := node.ID
	if kind == "float_caption" {
		content := p.children(node)
		if p.inlineCaptions[id] {
			return "<div id=\"" + id + "\" data-structure=\"float_caption\" class=\"figcaption\">" + content + "</div>"
		}
		return "<figcaption id=\"" + id + "\" data-structure=\"float_caption\">" + content + "</figcaption>"
	}
	for caption, tag := range htmlkit.CaptionTagsNode(node, p.doc.Nodes) {
		if tag == "div" {
			if p.inlineCaptions == nil {
				p.inlineCaptions = map[string]bool{}
			}
			p.inlineCaptions[caption] = true
		}
	}
	outerCaption := p.caption
	p.caption = nil
	caption := ""
	for _, child := range node.Children {
		if p.node(child).Type == "float_caption" {
			p.caption = p.node(child)
			caption = child
			break
		}
	}
	if kind == "table_float" && caption != "" {
		p.nameTables(node)
	}
	content := p.children(node)
	p.caption = outerCaption
	label := ""
	if htmlkit.FigureGroupedNode(p.root, node, p.doc.Nodes) {
		label = " role=\"group\""
	}
	return "<figure id=\"" + id + "\" data-structure=\"" + kind + "\" class=\"" + kind + "\" style=\"margin:0\"" + label + ">" + content + "</figure>"
}
