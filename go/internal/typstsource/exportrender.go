package typstsource

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// ---- one pass ----

func (e *exporter) renderDocument() string {
	e.resetState()
	parts := []string{}
	for _, id := range e.node(e.document.Root).Children {
		output := e.renderNode(id)
		if output != "" && e.slideBegun && e.sectionPagePara(e.node(id)) {
			// A slide deck's section page among the root paragraphs (slides.go).
			output = "#pagebreak()\n\n" + sectionPageLine(output, e.node(id))
		}
		if output != "" {
			parts = append(parts, output)
			e.slideBegun = true
		}
	}
	if closing := e.closeAbstract(); closing != "" {
		parts = append(parts, closing)
	}
	body := strings.Join(parts, "\n\n")
	settings := e.settings()
	front := e.frontMatter()
	if front != "" && e.page.columns > 1 {
		// A two-column class sets its title block full-width (parent scope); in the
		// column flow it would stand in the first column only.
		front = "#place(top, float: true, scope: \"parent\")[\n" + front + "\n]"
	}
	sections := []string{}
	for _, part := range []string{header, settings, e.bibliographySetup(), front, e.licenceBlock(), body} {
		if part != "" {
			sections = append(sections, part)
		}
	}
	return strings.Join(sections, "\n\n") + "\n"
}

func (e *exporter) resetState() {
	e.losses = []Loss{}
	e.frozen, e.unexpressed, e.collapsed = 0, 0, 0
	e.footnotes = newSeries("%s")
	e.noteDirectives = map[string]seriesDirective{}
	for _, id := range e.document.NoteOrder {
		if _, done := e.noteDirectives[id]; !done {
			e.noteDirectives[id] = e.footnotes.next(notePrinted(e.node(id)))
		}
	}
	e.footnoteLabels = map[string]string{}
	e.footnotesWritten = map[string]bool{}
	e.equations = newSeries("(%s)")
	e.series = map[string]*series{}
	e.seriesOrder = nil
	e.currentSection, e.segment, e.topSection = nil, nil, nil
	e.scopeDepth = 0
	e.scopeSwitched = false
	// Front matter prints before the body, so a deck with a title or authors has begun.
	e.slideBegun = len(e.titleBlocks) > 0 || len(e.authors) > 0
	e.pendingQedMark = ""
	e.hoisted = nil
	e.abstractOpen = false
	e.claimedLabels = map[string]bool{}
	e.theoremKinds = nil
	e.kindNumbering = map[string]string{}
	e.floatStyles = nil
	e.sectioned = nil
	e.shiftedLabels = map[string]string{}
	e.headingFormats = map[headingKey]headingFormat{}
	e.headingPlan = e.planHeadings()
}

// seriesFor is @series[kind]: a series made on first use, starting in the current section.
func (e *exporter) seriesFor(kind string) *series {
	if found, ok := e.series[kind]; ok {
		return found
	}
	created := newSeries("%s")
	created.setSection(e.currentSection)
	created.romanSection = e.sectionIsRoman()
	e.series[kind] = created
	e.seriesOrder = append(e.seriesOrder, kind)
	return created
}

// settings: global settings learned in the first pass: float supplements, references, resets.
func (e *exporter) settings() string {
	setup := e.page
	if setup.width == 0 {
		setup = derivePageSetup(e.document, layoutData{})
	}
	lines := []string{"#show <ltd-nonumber>: set math.equation(numbering: none)",
		"#show <ltd-aligned>: set math.equation(numbering: none)", e.tagClearance(),
		`#show figure.where(kind: "ltd-bibitem"): set block(breakable: true)`}
	if setup.tagsLeft {
		// LaTeX printed the numbers at the left margin (eqnumbers.go): flush them at the
		// container's start (a column's left edge in two columns), the formula centred
		// between them as Typst centres every display.
		lines = append(lines, "#set math.equation(number-align: start)")
	}
	lines = append(setup.pageLines(), lines...)

	// The document's declared language (decision 080) and its normalsize (pagesetup.go);
	// Typst's own defaults are English and 11pt.
	if line := setup.textLine(e.language.present, e.language.source, e.language.tag); line != "" {
		lines = append([]string{line}, lines...)
	}
	if line := setup.parLine(); line != "" {
		lines = append(lines, line)
	}
	for _, style := range e.floatStyles {
		lines = append(lines, fmt.Sprintf("#show figure.where(kind: %s): set figure(supplement: [%s])", style.kind, escape(style.supplement)),
			fmt.Sprintf("#show figure.where(kind: %s): set figure.caption(separator: [%s])", style.kind, escape(style.separator)))
	}
	lines = append(lines, e.headingReferences(), probe)
	if line := e.slideFitSetup(); line != "" {
		lines = append(lines, line)
	}
	if len(e.sectioned) > 0 {
		// The counters a section restarts are those whose numbering is section-relative from the place it
		// became so (ltd-reset, filled there): headings before it restart nothing.
		lines = append(lines, "#let "+resetStateName+" = state(\""+resetStateName+"\", ())",
			"#show heading.where(level: 1): it => { context { for c in "+resetStateName+".get() { c.update(0) } }; it }")
	}
	return strings.Join(lines, "\n")
}

// tagClearance: Typst centres a numbered display over the whole container
// and flushes its number at the right edge, so a wide display's last glyph
// prints over the number's "(" (papers6/0785 (3.15), (3.20)). As amsmath
// does, a display whose number would stand within 1em of the formula drops
// the number to a line of its own at the right. The element keeps its
// numbering, so counters, probes and references are unchanged; the body is
// centred over the container, so the clearance is the container width less
// the body and twice the tag and gap widths; the body is measured as a
// block equation, as printed, since a bare body measures narrow without
// its math spacing. The acceptance checker's
// marker build turns it off with the ltd-tag-below state: there a second
// equation element would nest a second pair of markers inside the first.
// ltd-aligned-tags pads a merged display's tag column to the block's width, so each
// row's number stands at the right edge (off in the marker build likewise). A document
// whose numbers LaTeX set at the left (eqnumbers.go) mirrors both: number-align: start
// in the settings, the dropped tag aligned left here, and the merged tag column first.
const tagClearance = tagBelowState + "\n" + `#show math.equation.where(block: true): it => context if it.has("label") and it.label == <ltd-measure> { it } else {
  let numbered = it.numbering != none
  layout(size => {
    let body = measure([#math.equation(block: true, numbering: none, it.body) <ltd-measure>]).width
    let gap = measure([m]).width
    let tag = if numbered { numbering(it.numbering, ..counter(math.equation).at(it.location())) } else { none }
    let tagged = numbered and ltd-tag-below.at(it.location())
    let tag-width = if numbered { measure(tag).width } else { 0pt }
    let needed = body + if numbered { 2 * tag-width + 2 * gap } else { 0pt }
    if body > size.width {
      // Wider than the column: a display is never wrapped, so it is scaled down to the container
      // (numbering, label and tag column kept: the element itself is scaled, in a box as wide as it
      // and its tag need).
      let f = size.width / needed
      scale(x: f * 100%, y: f * 100%, reflow: true, box(width: needed, it))
    } else if tagged and needed > size.width {
      block(width: 100%)[ #math.equation(block: true, numbering: none, it.body) #v(0.7em) #align(right)[#tag] #v(0.7em) ]
    } else { it }
  })
}
` + "\n" + alignedTagsHelper

// tagBelowState and alignedTagsHelper are definitions a book's chapter files repeat when they use them
// (chapterImports): a chapter imports only the preamble, not main.typ's settings.
// tagClearanceFor is the tagClearance show rule (above), mirrored to the left for a
// leqno document: the dropped number aligns at the container's start, not its right.
func (e *exporter) tagClearance() string {
	if e.page.tagsLeft {
		return strings.Replace(tagClearance, "#align(right)[#tag]", "#align(left)[#tag]", 1)
	}
	return tagClearance
}

const tagBelowState = `#let ltd-tag-below = state("ltd-tag-below", true)`

const alignedTagsHelper = `#let ltd-aligned-tags(tags, plain, tagged) = context {
  if not ltd-tag-below.get() { tagged(0pt) } else {
    layout(size => {
      let wide = calc.max(..tags.map(t => measure(t).width))
      let gap = measure([m]).width
      let room = size.width - measure(plain).width - wide
      if room >= gap { tagged(room) } else {
        // The block and its number cannot stand a gap apart in the container: scale both to fit.
        let needed = measure(plain).width + wide + gap
        let f = size.width / needed
        scale(x: f * 100%, y: f * 100%, reflow: true, box(width: needed, tagged(gap)))
      }
    })
  }
}`

// ---- structure ----

// renderNode is a node's Typst followed by the long descriptions of the images it holds that no
// node inside it placed (decision 110); inside a float they wait for the figure's end.
func (e *exporter) renderNode(id string) string {
	if e.floatDepth > 0 {
		return e.renderNodeOnly(id)
	}
	outer := e.longDescriptions
	e.longDescriptions = nil
	output := joinPresent("\n\n", e.renderNodeOnly(id), strings.Join(e.longDescriptions, "\n\n"))
	e.longDescriptions = outer
	return e.stickyLeadIn(output, id, e.nextSibling(id))
}

// renderNodeOnly wraps the abstract's blocks in #abstract[...]: it opens before the first block that
// prints and closes after the last block of the abstract, printed or not (its heading line is consumed
// by the template's own title, papers/0015). The last block may stand inside a container that renders
// it without a renderNodeOnly of its own (a list item's first paragraph, papers/0217's PACS numbers):
// the wrap then opens before and closes after the outermost ancestor whose last descendant is that
// block, so the rest of the body never lands inside the abstract block.
func (e *exporter) renderNodeOnly(id string) string {
	e.tableScaleReport(id)
	output := e.renderKind(id)
	if len(e.abstractBlocks) == 0 || e.floatDepth > 0 {
		return output
	}
	if output != "" && !e.abstractOpen && e.holdsAbstractBlock(id) {
		output = e.abstractOpenLine() + output
		e.abstractOpen = true
	}
	if e.abstractClosesAt(id) {
		output = joinPresent("\n", output, e.closeAbstract())
	}
	return output
}

// tableScaleReport: a table a whole-table layout shrinks (wholeTable, tablefit.go) is a loss of
// fidelity, and the writer says so: it is shrunk only when its recorded height runs past the
// layout's height under its float's caption reserve, by the ratio of the two. The report names
// the table (its first cell's words) and the factor.
func (e *exporter) tableScaleReport(id string) {
	if e.nodes == nil {
		return
	}
	// Only a node holding a grid can report; skipping the rest keeps the anchored
	// neighbour lookup off every other block of a hand-built or whole page.
	holdsGrid := false
	if e.nodes[id] == nil {
		return
	}
	for _, span := range e.nodes[id].Content {
		if span != nil && span.Grid != nil {
			holdsGrid = true
			break
		}
	}
	if !holdsGrid {
		return
	}
	in, anchor := "", ""
	if e.tableFloat != nil {
		in = e.tableFloat.ID
	} else {
		anchor = id
	}
	if !e.parentFloatedIn(in, anchor) || e.tableScaleLimitFor(anchor) <= 0 {
		return
	}
	e.tableScaleReportNode(e.nodes[id])
}

// gridScaled: a grid this pass set whole beside a parent float and shrank: a breakable grid
// (tableDepth 1, the layout wholeTable writes -- in a table float, or at the top level beside
// a near parent float) whose height runs past the layout under the caption reserve. A grid
// with no parent neighbour is never scaled, and not reported.
func (e *exporter) gridScaled(grid *paperdoc.Grid) bool {
	in, anchor := "", ""
	if e.tableFloat != nil {
		in = e.tableFloat.ID
	} else {
		anchor = e.gridAnchor(grid)
	}
	limit := e.tableScaleLimitFor(anchor)
	height := tableModelHeight(grid)
	scaled := e.tableDepth == 1 && tableBreakable(grid) && e.parentFloatedIn(in, anchor) &&
		limit > 0 && height > limit

	return scaled
}

// tableScaleReportNode: tableScaleReport over one node's own grids, not those of its child
// blocks, which renderNodeOnly reports for themselves.
func (e *exporter) tableScaleReportNode(node *paperdoc.Node) {
	if node == nil {
		return
	}
	anchor := ""
	if e.tableFloat == nil {
		anchor = node.ID
	}
	limit := e.tableScaleLimitFor(anchor)
	for _, span := range node.Content {
		if span == nil || span.Grid == nil {
			continue
		}
		grid := span.Grid
		height := tableModelHeight(grid)
		if !e.gridScaled(grid) {
			continue
		}
		name := gridName(grid)
		e.losses = append(e.losses, Loss{Node: name, Reason: "table " + name + " set whole beside a float spanning the columns, " +
			"scaled to " + strconv.FormatFloat(rubyRound(100*limit/height), 'f', -1, 64) + "% of its recorded height"})
	}
}

// gridName: the words a table is called by: its first cell's whole text (a loss report may be
// long; no part of the name is cut), else its id.
func gridName(grid *paperdoc.Grid) string {
	if len(grid.Cells) > 0 && grid.Cells[0] != nil {
		words := []string{}
		for _, span := range grid.Cells[0].Content {
			if span != nil && span.Type == "text" && span.Text != nil {
				words = append(words, *span.Text)
			}
		}
		if name := strings.Join(words, " "); name != "" {
			return name
		}
	}
	if id, ok := grid.Extra["id"].(string); ok && id != "" {
		return id
	}
	return "a table"
}

// holdsAbstractBlock: the node's subtree holds an abstract block.
func (e *exporter) holdsAbstractBlock(id string) bool {
	found := false
	e.walk(id, func(node *paperdoc.Node) {
		if slices.Contains(e.abstractBlocks, node.ID) {
			found = true
		}
	})
	return found
}

// abstractClosesAt: id is the outermost ancestor (the block itself included, the document root
// excluded) whose subtree ends with the abstract's last block: no ancestor of id also ends with
// that block, so the closer lands here and not inside a container's own brackets.
func (e *exporter) abstractClosesAt(id string) bool {
	last := e.abstractBlocks[len(e.abstractBlocks)-1]
	if !e.isAncestorOrSelf(id, last) || !e.endsWithBlock(id, last) {
		return false
	}
	parent := e.parents[id]
	if parent == "" || parent == e.document.Root {
		return true
	}
	return !e.endsWithBlock(parent, last)
}

// isAncestorOrSelf: anc is id or an ancestor of id in the document tree.
func (e *exporter) isAncestorOrSelf(anc, id string) bool {
	for current := id; current != ""; current = e.parents[current] {
		if current == anc {
			return true
		}
	}
	return false
}

// endsWithBlock: id's subtree ends with last: in document order nothing of the
// subtree follows last except what is inside last itself (a paragraph's spans
// stand after it in its own subtree).
func (e *exporter) endsWithBlock(id, last string) bool {
	passed, ok := false, true
	var visit func(nid string)
	visit = func(nid string) {
		node := e.node(nid)
		if node == nil || !ok {
			return
		}
		if nid == last {
			passed = true
			return
		}
		if passed {
			ok = false
			return
		}
		for _, child := range node.Children {
			visit(child)
		}
	}
	visit(id)
	return ok
}

// abstractOpenLine: the abstract block as LaTeX prints it, from the recorded spans, never the
// class name: the body at its recorded size; a run-in title already stands in the first
// paragraph with its own spans (bold italic, small caps); a title on a line of its own prints
// on that line, at its recorded size and alignment; no title, no heading line.
func (e *exporter) abstractOpenLine() string {
	open := "#block(width: 100%, inset: (x: 2em))["
	if e.abstractBodySize > 0 && e.belowBodySize(e.abstractBodySize) {
		open += "#set text(size: " + ptText(e.abstractBodySize) + ")\n"
	} else {
		open += "\n"
	}
	if e.abstractRunIn || e.abstractHeadingBlock == "" {
		return e.floatAbstract(open)
	}
	node := e.node(e.abstractHeadingBlock)
	line := strip(e.inline(node.Content, node.ID, 0))
	if pt, ok := dominantSizePt(blockSpans(node)); ok && pt != e.abstractBodySize {
		line = "#block[#set text(size: " + ptText(pt) + ")\n" + line + "]"
	}
	if ptrText(node.Align) == "center" {
		line = "#align(center)[" + line + "]"
	}
	return e.floatAbstract(open + line + "\n\n")
}

// floatAbstract: a two-column class sets its abstract full-width, above the columns.
func (e *exporter) floatAbstract(open string) string {
	if e.page.columns > 1 {
		return "#place(top, float: true, scope: \"parent\")[" + open
	}
	return open
}

// closeAbstract: the bracket that ends an open abstract, else nothing.
func (e *exporter) closeAbstract() string {
	if !e.abstractOpen {
		return ""
	}
	e.abstractOpen = false
	if e.page.columns > 1 {
		return "]]"
	}
	return "]"
}

func (e *exporter) renderKind(id string) string {
	if e.consumed[id] {
		return ""
	}
	node := e.node(id)
	kind := node.Type
	switch {
	case typstSource(kind) == "children":
		return e.children(node)
	case kind == "heading" || kind == "paragraph":
		if _, ok := e.headingInfo[id]; ok {
			return e.heading(node)
		}
		return e.smallPrint(node, e.paragraph(node))
	case kind == "display_math":
		return e.display(node)
	case kind == "theorem":
		return e.theorem(node)
	case kind == "proof":
		return e.proof(node)
	case kind == "code":
		return e.code(node)
	case kind == "ordered_list" || kind == "unordered_list" || kind == "description_list":
		return e.list(node)
	case kind == "figure_float" || kind == "table_float":
		return e.float(node)
	case kind == "document_page_total":
		// The page total's label (lastpage's TotPages, papers/0097) prints nothing where it is set;
		// its references link to it.
		return e.anchors(node)
	}
	return ""
}

func (e *exporter) children(node *paperdoc.Node) string {
	return e.renderNodeSlice(node.Children)
}

// tabbingLabel: a paragraph holding only a case number ("0.", "3a.") -- one tabbing row's
// label, which the collector set as its own paragraph (papers2/0469).
var tabbingLabel = regexp.MustCompile(`\A\s*\d+[a-z]?\.\s*\z`)

// tabbingMerges: where a sibling sequence holds two or more such labels it is a tabbing: each
// label (a run of them, "3." then "3a.") opens the row its following paragraph holds, and they
// are written as one line together (defect 6) instead of the label alone on its own.
func (e *exporter) tabbingMerges(ids []string) map[int][]int {
	// A plain paragraph: neither a bibliography item nor a heading paragraph.
	body := func(id string) bool {
		if e.node(id).Type != "paragraph" || len(e.bibliography[id]) > 0 {
			return false
		}
		_, heading := e.headingInfo[id]
		return !heading
	}
	label := func(id string) bool { return body(id) && tabbingLabel.MatchString(plain(e.node(id))) }
	count := 0
	for _, id := range ids {
		if label(id) {
			count++
		}
	}
	if count < 2 {
		return nil
	}
	merges := map[int][]int{}
	for index := range len(ids) {
		if !label(ids[index]) {
			continue
		}
		row := []int{index}
		next := index + 1
		for next < len(ids) && label(ids[next]) {
			row = append(row, next)
			next++
		}
		if next < len(ids) && body(ids[next]) {
			merges[index] = append(row, next)
		}
	}
	if len(merges) == 0 {
		return nil
	}
	return merges
}

func (e *exporter) renderNodeSlice(ids []string) string {
	merges := e.tabbingMerges(ids)
	outputs := []string{}
	kept := []string{}
	for index, id := range ids {
		var output string
		if row, ok := merges[index]; ok {
			// The row's labels and its paragraph, written once here; every part is consumed,
			// so none is written again below.
			labels := []string{}
			for _, at := range row {
				e.consumed[ids[at]] = true
			}
			for _, at := range row[:len(row)-1] {
				labels = append(labels, escape(strip(plain(e.node(ids[at])))))
			}
			body := e.paragraph(e.node(ids[row[len(row)-1]]))
			output = joinPresent(" ", strings.Join(labels, " "), body)
		} else {
			output = e.renderNode(id)
		}
		if e.scopeDepth == 0 && len(e.hoisted) > 0 {
			hoisted := strings.Join(e.hoisted, "\n")
			e.hoisted = nil
			e.scopeSwitched = false
			output = joinPresent("\n", hoisted, output)
		}
		if output != "" {
			// A slide deck's section page closing a frame (slides.go).
			output = e.slideSectionPage(id, index == len(ids)-1, output)
			outputs = append(outputs, output)
			kept = append(kept, id)
			e.slideBegun = true
		}
	}
	// A slide deck's frame bodies are fitted to their page (slides.go).
	outputs = e.slideFrameFit(kept, outputs)
	return strings.Join(outputs, "\n\n")
}

func joinPresent(separator string, parts ...string) string {
	present := []string{}
	for _, part := range parts {
		if part != "" {
			present = append(present, part)
		}
	}
	return strings.Join(present, separator)
}

// scoped: #set and #let are scoped to their content block: inside one they move before the
// top-level block that contains it. Counter updates work anywhere and stay.
func (e *exporter) scoped(line string) string {
	e.trackRule(line)
	if e.scopeDepth == 0 {
		return line
	}
	e.hoisted = append(e.hoisted, line)
	return ""
}

func (e *exporter) nested(render func() string) string {
	e.scopeDepth++
	defer func() { e.scopeDepth-- }()
	return render()
}

// ---- labels ----

// anchors: the node's labels not placed yet, as link targets (#metadata) where they are written.
func (e *exporter) anchors(node *paperdoc.Node) string {
	return e.anchorsOf(e.labelsByTarget[node.ID], "")
}

// anchorsOf: the names not placed yet, other than skip (the element's own label, placed after
// its body), as link targets: the second label of a heading or display, a label on a theorem's
// head paragraph. Their references print LaTeX's number through a link.
func (e *exporter) anchorsOf(names []string, skip string) string {
	parts := []string{}
	for _, name := range names {
		if e.claimedLabels[name] || name == skip {
			continue
		}
		if _, ok := e.placed[name]; ok {
			continue
		}
		e.placed[name] = anchor
		parts = append(parts, "#metadata(none) <"+e.labels[name]+">")
	}
	return strings.Join(parts, " ")
}

func (e *exporter) ownLabel(node *paperdoc.Node) string {
	for _, name := range e.labelsByTarget[node.ID] {
		if !e.claimedLabels[name] {
			return name
		}
	}
	return ""
}

func (e *exporter) labelNumber(name string) string {
	if e.document == nil {
		return ""
	}
	if name == unnamedLabel {
		name = ""
	}
	if label, ok := e.document.Labels[name]; ok && label != nil {
		return ptrText(label.Number)
	}
	return ""
}

// labelSuffix: a label on an element: @label can refer to it when it is numbered, #link
// otherwise. A label LaTeX numbered otherwise than this element prints is no reference to it:
// a link target only, so references keep the number LaTeX printed.
func (e *exporter) labelSuffix(name string, numbered bool, printed *string) string {
	if name == "" {
		return ""
	}
	if _, ok := e.placed[name]; ok {
		return ""
	}
	if printed != nil && comparableNumber(e.labelNumber(name)) != comparableNumber(*printed) {
		numbered = false
	}
	e.placed[name] = anchor
	if numbered {
		e.placed[name] = element
	}
	return " <" + e.labels[name] + ">"
}
