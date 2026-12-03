package typstsource

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Block structure of the source-faithful writer (TypstSourceBlocks): displays, theorems,
// proofs, lists, floats and tables.

var (
	alignment     = regexp.MustCompile(`<mtable class="(?:align|gather|alignat|flalign|multline|split)`)
	boldHead      = regexp.MustCompile(`\A[ \t\n\v\f\r]*(\p{L}+\.?)[ \t\n\v\f\r]+([\p{L}\p{N}][\p{L}\p{N}.]*?)[ \t\n\v\f\r]*\z`)
	itemLabel     = regexp.MustCompile(`\A[ \t\n\v\f\r]*(\(?)([0-9ivxlcIVXLC]+|[a-zA-Z])([.)])?[ \t\n\v\f\r]+`)
	bullet        = regexp.MustCompile(`\A[ \t\n\v\f\r]*[•·∙◦▪–\-*][ \t\n\v\f\r]+`)
	captionHead   = regexp.MustCompile(`\A[ \t\n\v\f\r]*(\p{L}+\.?)[ \t\n\v\f\r]+([\p{L}\p{N}][\p{L}\p{N}.]*?)[ \t\n\v\f\r]*([:.])[ \t\n\v\f\r]*`)
	proofHead     = regexp.MustCompile(`\A[ \t\n\v\f\r]*(Proof(?: of [^.]*)?)\.[ \t\n\v\f\r]*`)
	proofEnd      = regexp.MustCompile(`[ \t\n\v\f\r]*(?:□|∎|\\?\[?QED\\?\]?)[ \t\n\v\f\r]*\z`)
	nonIdentifier = regexp.MustCompile(`[^a-z0-9]`)
)

var restated = []string{"restatable", "document"}

var reserved = []string{"align", "block", "box", "cite", "figure", "footnote", "heading", "image", "link", "list", "enum",
	"table", "terms", "text", "ref", "proof", "abstract", "bibitem", "math", "par", "emph", "strong", "raw", "quote",
	"outline", "title", "grid", "stack", "page", "place"}

var cellAlignments = map[string]string{"l": "left", "c": "center", "r": "right", "d": "right"}

// ---- displays ----

func (e *exporter) display(node *paperdoc.Node) string {
	spans := node.Content
	index := e.displayFormula(spans)
	if index < 0 {
		// A display set as a table (an equation in a minipage in a tabular) has no formula to carry its
		// label: the label marks the place, and its references print LaTeX's number through a link.
		return joinPresent("\n", e.inline(spans, node.ID, 0), e.anchors(node))
	}
	math := e.node(reqStr(spans[index].Node, "node"))
	rows := []*paperdoc.Node{}
	for _, id := range math.Children {
		if child := e.node(id); child.Type == "math_row" {
			rows = append(rows, child)
		}
	}
	tagged := []*paperdoc.Node{}
	for _, row := range rows {
		if strip(ptrText(row.Tag)) != "" {
			tagged = append(tagged, row)
		}
	}
	if len(tagged) > 1 {
		return e.displayRows(node, math, rows)
	}
	tags := slices.Clone(e.tags[node.ID])
	for _, row := range tagged {
		tags = append(tags, rowTag(row))
	}
	for _, span := range spans {
		if text := strip(ptrText(span.Text)); span.Type == "text" && tagPattern.MatchString(text) {
			tags = append(tags, text)
		}
	}
	tags = append(tags, e.mathTags(spans, index)...)
	var tag *string
	if len(tags) > 0 {
		tag = &tags[0]
	}
	candidates := e.displayCandidates(node, rows)
	label := e.pickLabel(candidates, tag)
	return joinPresent("\n", e.equation(e.displayBody(math), tag, label), e.anchorsOf(candidates, ""))
}

// displayCandidates: the labels a display may carry: its own, its tag paragraph's ((16) set
// beside it) and its rows'.
func (e *exporter) displayCandidates(node *paperdoc.Node, rows []*paperdoc.Node) []string {
	names := slices.Concat(e.labelsByTarget[node.ID], e.tagLabels[node.ID])
	for _, row := range rows {
		names = append(names, e.labelsByTarget[row.ID]...)
	}
	return names
}

// pickLabel: the element's label among the candidates: the first whose LaTeX number is the
// printed tag (a subequation row's (9a) over its group's (9)), else the first. A claimed label
// is another element's.
func (e *exporter) pickLabel(candidates []string, tag *string) string {
	free := slices.DeleteFunc(slices.Clone(candidates), func(name string) bool { return e.claimedLabels[name] })
	if len(free) == 0 {
		return ""
	}
	if tag != nil {
		for _, name := range free {
			if comparableNumber(e.labelNumber(name)) == comparableNumber(*tag) {
				return name
			}
		}
	}
	return free[0]
}

// displayFormula is the index of the display's own formula: its block formula, not an inline
// formula of a tag typeset with math (\tag{$A$} reads "(" 𝐴 ")" beside it); else its first formula.
func (e *exporter) displayFormula(spans []*paperdoc.Span) int {
	first := -1
	for index, span := range spans {
		if span.Type != "math" {
			continue
		}
		if strings.Contains(ptrText(e.node(reqStr(span.Node, "node")).MathML), `display="block"`) {
			return index
		}
		if first < 0 {
			first = index
		}
	}
	return first
}

// mathTags: the spans before or after the display formula that hold a formula and print "(…)"
// are a tag typeset with math, read as its characters ((A) for \tag{$A$}).
func (e *exporter) mathTags(spans []*paperdoc.Span, display int) []string {
	tags := []string{}
	for _, part := range [][]*paperdoc.Span{spans[:display], spans[display+1:]} {
		if !slices.ContainsFunc(part, func(span *paperdoc.Span) bool { return span.Type == "math" }) {
			continue
		}
		if tag, ok := e.tagText(part); ok {
			tags = append(tags, tag)
		}
	}
	return tags
}

func rowTag(row *paperdoc.Node) string {
	tag := strip(ptrText(row.Tag))
	return "(" + strings.TrimSuffix(strings.TrimPrefix(tag, "("), ")") + ")"
}

// displayRows: one display per numbered row: Typst numbers whole equations.
func (e *exporter) displayRows(node, math *paperdoc.Node, rows []*paperdoc.Node) string {
	cells, ok := e.math.rows(reqStr(math.MathML, "mathml"))
	candidates := e.displayCandidates(node, rows)
	// Rows the MathML does not give one by one: one equation, its row numbers not written
	// (counted in the report); its labels are link targets after it.
	if !ok || len(cells) != len(rows) {
		e.collapsed++
		return joinPresent("\n", e.equation(e.displayBody(math), nil, ""), e.anchorsOf(candidates, ""))
	}
	equations := make([]string, len(rows), len(rows)+1)
	for index, row := range rows {
		var tag *string
		if strip(ptrText(row.Tag)) != "" {
			text := rowTag(row)
			tag = &text
		}
		label := e.pickLabel(e.labelsByTarget[row.ID], tag)
		equations[index] = e.equation(strings.Join(cells[index], " & "), tag, label)
	}
	// The display's own labels and the rows' others follow as link targets.
	if anchors := e.anchorsOf(candidates, ""); anchors != "" {
		equations = append(equations, anchors)
	}
	return strings.Join(equations, "\n")
}

func (e *exporter) displayBody(math *paperdoc.Node) (body string) {
	defer e.lost(math.ID, &body)
	mathml := reqStr(math.MathML, "mathml")
	if alignment.MatchString(mathml) {
		if rows, ok := e.math.rows(mathml); ok {
			joined := make([]string, len(rows))
			for index, row := range rows {
				joined[index] = strings.Join(row, " & ")
			}
			return strings.Join(joined, " \\\n  ")
		}
	}
	return e.math.convert(mathml)
}

func (e *exporter) equation(body string, tag *string, label string) string {
	if tag == nil {
		return "$ " + body + " $ <ltd-nonumber>"
	}
	directive := e.equations.next(*tag)
	lines := []string{}
	if directive.mode != nil {
		if e.scopeDepth > 0 {
			e.scopeSwitched = true
		}
		lines = append(lines, e.scoped("#set math.equation(numbering: "+e.equations.numbering(*directive.mode)+")"))
		if directive.mode.kind == "sectioned" {
			lines = append(lines, e.resetBySection("counter(math.equation)"))
		}
	}
	if directive.update != nil {
		lines = append(lines, "#counter(math.equation).update("+directive.update.String()+")")
	}
	// A footnote is set with the document's first styles, before the numbering's #set: its
	// equations print and count only with a numbering of their own.
	// The same holds in a block whose numbering #set is hoisted out: where the numbering changes inside
	// it, the hoisted sets of one block collapse into the last, so each equation carries its own
	// (papers6/1404: (i) and (ii) in one lemma).
	override := directive.override
	if override == nil && (e.noteDepth > 0 || e.scopeSwitched) {
		override = tag
	}
	if label != "" {
		e.labelNumbers[label] = strings.TrimSuffix(strings.TrimPrefix(*tag, "("), ")")
		// A numbering function prints the whole tag, parentheses included, where a reference
		// to it is set: (@eq) would print ((5a)).
		if override != nil {
			e.labelNumbers[label] = *override
		}
	}
	suffix := e.labelSuffix(label, true, tag)
	if override != nil {
		lines = append(lines, "#math.equation(block: true, numbering: _ => "+typstString(*override)+", $"+body+"$)"+suffix)
	} else {
		lines = append(lines, "$ "+body+" $"+suffix)
	}
	return strings.Join(lines, "\n")
}

// resetBySection: from here the counter restarts at each top-level section; the line records it.
func (e *exporter) resetBySection(counter string) string {
	if !slices.Contains(e.sectioned, counter) {
		e.sectioned = append(e.sectioned, counter)
	}
	return "#ltd-reset.update(a => a + (" + counter + ",))"
}
