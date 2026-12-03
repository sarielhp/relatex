package typstsource

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// ---- one pass ----

func (e *exporter) renderDocument() string {
	e.resetState()
	parts := []string{}
	for _, id := range e.node(e.document.Root).Children {
		if output := e.renderNode(id); output != "" {
			parts = append(parts, output)
		}
	}
	if closing := e.closeAbstract(); closing != "" {
		parts = append(parts, closing)
	}
	body := strings.Join(parts, "\n\n")
	settings := e.settings()
	front := e.frontMatter()
	sections := []string{}
	for _, part := range []string{header, settings, e.bibliographySetup(), front, body} {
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
	lines := []string{"#show <ltd-nonumber>: set math.equation(numbering: none)"}
	// The document's declared language (decision 080); Typst's own default is English.
	if e.language.present && e.language.source != "default" {
		lines = append([]string{"#set text(" + typstLanguage(e.language.tag) + ")"}, lines...)
	}
	for _, style := range e.floatStyles {
		lines = append(lines, fmt.Sprintf("#show figure.where(kind: %s): set figure(supplement: [%s])", style.kind, escape(style.supplement)),
			fmt.Sprintf("#show figure.where(kind: %s): set figure.caption(separator: [%s])", style.kind, escape(style.separator)))
	}
	lines = append(lines, e.headingReferences(), probe)
	if len(e.sectioned) > 0 {
		// The counters a section restarts are those whose numbering is section-relative from the place it
		// became so (ltd-reset, filled there): headings before it restart nothing.
		lines = append(lines, "#let "+resetStateName+" = state(\""+resetStateName+"\", ())",
			"#show heading.where(level: 1): it => { context { for c in "+resetStateName+".get() { c.update(0) } }; it }")
	}
	return strings.Join(lines, "\n")
}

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
	return output
}

// renderNodeOnly wraps the abstract's blocks in #abstract[...]: it opens before the first block that
// prints and closes after the last block of the abstract, printed or not (its heading line is consumed
// by the template's own title, papers/0015).
func (e *exporter) renderNodeOnly(id string) string {
	output := e.renderKind(id)
	if !slices.Contains(e.abstractBlocks, id) || e.floatDepth > 0 {
		return output
	}
	if output != "" && !e.abstractOpen {
		output = "#abstract[\n" + output
		e.abstractOpen = true
	}
	if id == e.abstractBlocks[len(e.abstractBlocks)-1] {
		output = joinPresent("\n", output, e.closeAbstract())
	}
	return output
}

// closeAbstract: the bracket that ends an open abstract, else nothing.
func (e *exporter) closeAbstract() string {
	if !e.abstractOpen {
		return ""
	}
	e.abstractOpen = false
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
		return e.paragraph(node)
	case kind == "display_math":
		return e.display(node)
	case kind == "theorem":
		return e.theorem(node)
	case kind == "proof":
		return e.proof(node)
	case kind == "code":
		return e.code(node)
	case kind == "ordered_list" || kind == "unordered_list":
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

func (e *exporter) renderNodeSlice(ids []string) string {
	outputs := []string{}
	for _, id := range ids {
		output := e.renderNode(id)
		if e.scopeDepth == 0 && len(e.hoisted) > 0 {
			hoisted := strings.Join(e.hoisted, "\n")
			e.hoisted = nil
			e.scopeSwitched = false
			output = joinPresent("\n", hoisted, output)
		}
		if output != "" {
			outputs = append(outputs, output)
		}
	}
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
