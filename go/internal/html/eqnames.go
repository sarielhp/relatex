package html

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// equationGroup is the role and accessible name of a display a reference lands in (the block
// itself or a row of its formula): "Equation (3)" by its printed tag, so following the link says
// where it arrived. The EPUB and preview.js keep this name, adding ", scrollable" when the
// display scrolls. A display no label targets, and any other block, gets none. The word is
// English, as the scrollable displays' name is. A display only a row of which is targeted takes
// the keyboard focus too (retargetRows).
func (p *Paper) equationGroup(identifier string, node *paperdoc.Node) string {
	if node.Type != "display_math" {
		return ""
	}
	if place, ok := p.equationLines()[identifier]; ok {
		name := equationName([]string{place.number}, "") + ", line " + itoa(place.line) + " of " + itoa(place.of)
		return p.equationNamed(identifier, name, p.equationTarget(identifier, node))
	}
	if !p.equationTarget(identifier, node) {
		return ""
	}
	cells, beside := p.tagParts(node)
	return p.equationNamed(identifier, equationName(cells, beside), true)
}

// equationNamed is a group's role and name, and the keyboard focus when a row of it is a reference's target.
func (p *Paper) equationNamed(identifier, words string, targeted bool) string {
	name := ` role="group" aria-label="` + htmlkit.Escape(words) + `"`
	if targeted && !p.focusTarget(identifier) {
		name = ` tabindex="-1"` + name
	}
	return name
}

// plainElements are the MathML elements of a number read as printed: digits, punctuation and text.
var plainElements = []string{"semantics", "annotation", "mrow", "mstyle", "mpadded", "mspace", "mn", "mo", "mtext"}

// plainNumber: an equation number read as printed ("(3.2)", "5a"), not a tag set in math
// (a letter, a script, a fraction).
func plainNumber(math *mathexport.Node) bool {
	return !slices.ContainsFunc(math.Descendants(), func(element *mathexport.Node) bool {
		return !slices.Contains(plainElements, element.Name)
	})
}

// formulaLink is a link that is one formula. An equation tagged in math is named from its content,
// by the linear form the equation's own name uses: the MathML is hidden from assistive technology
// and the name is clipped text beside it. An aria-label would have to hold the shown characters
// (WCAG 2.5.3, as axe reads it): "12" for a fraction, a capital italic for E_1. Any other formula
// link keeps its MathML and has an aria-label.
func (p *Paper) formulaLink(span *paperdoc.Span, formula string) string {
	open := "<a data-reference-label=\"" + htmlkit.Escape(mustString(span.LinkLabel, "link_label")) + "\" href=\"#" + htmlkit.Escape(*span.LinkTarget) + "\""
	attrs := p.repeatOf(span) + " data-kind=\"math\">"
	if name := p.mathTagName(span); name != "" {
		return open + attrs + "<span aria-hidden=\"true\">" + formula + "</span><span data-link-name style=\"" + clippedStyle + "\">" +
			htmlkit.Escape(name) + "</span></a>"
	}
	return open + " aria-label=\"" + htmlkit.Escape(p.soleFormulaName(span, formula)) + "\"" + attrs + formula + "</a>"
}

// webFormulaLink is a formula that leads to a web address, a piece of the title of a work as a rule. A number is named by an aria-label as
// printed. Any other formula is named from its content (formulaLink), by its words: the signs alone say "78" for 7/8, and nothing of a root
// (books/0008).
func (p *Paper) webFormulaLink(html string, link map[string]any, span *paperdoc.Span) string {
	href := fetchString(link, "href")
	opening := "<a data-external-link=\"" + htmlkit.Escape(toS(fetch(link, "id"))) + "\" href=\"" + htmlkit.Escape(href) + "\" rel=\"noopener noreferrer\" "
	attrs, formula, _ := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(html, "<span "), "</span>"), ">")
	if name := p.webFormulaName(span); name != "" {
		return opening + attrs + "><span aria-hidden=\"true\">" + formula + "</span><span data-link-name style=\"" + clippedStyle + "\">" +
			htmlkit.Escape(name) + "</span></a>"
	}
	formula = spacedLetters(formula)
	return opening + "aria-label=\"" + htmlkit.Escape(linkName(formula, href)) + "\" " + attrs + ">" + formula + "</a>"
}

// webFormulaName is what a formula that leads to a web address says, "" for a number as printed.
func (p *Paper) webFormulaName(span *paperdoc.Span) string {
	if plainNumber(p.spanMath(span)) {
		return ""
	}
	return apartFromWords(p.formulaWords(p.node(*span.Node), p.headerEnglish([]*paperdoc.Span{span})))
}

// soleFormulaName names a link that is one formula as any reference is named: the kind word
// before what it shows, unless the sentence or the text says it (\hyperref[x]{$k$}: "Definition 𝑘").
func (p *Paper) soleFormulaName(span *paperdoc.Span, formula string) string {
	name := p.formulaLinkName(span, formula)
	if named := p.referenceName(&paperdoc.Span{Type: "reference", Text: &name, Label: span.LinkLabel, Target: span.LinkTarget}, p.previous); named != "" {
		return named
	}
	return name
}

// mathTagName is the linear form of a formula that links to an equation by a tag set in math
// ("1/2", "E_1", not the glyphs 12 and E1), "" for any other link.
func (p *Paper) mathTagName(span *paperdoc.Span) string {
	if kind, fixed := p.referenceKind(span.LinkLabel, *span.LinkTarget); !fixed || kind != "Equation" {
		return ""
	}
	math := p.spanMath(span)
	if plainNumber(math) {
		return ""
	}
	return mathexport.AltText(math)
}

// spanMath is the parsed MathML of a formula span.
func (p *Paper) spanMath(span *paperdoc.Span) *mathexport.Node {
	return mathexport.ParsePaper(mustString(p.node(mustString(span.Node, "node")).MathML, "mathml"))
}

// formulaLinkName names a formula inside a link of several pieces, which has an aria-label. One to
// an equation reads in the linear form the equation's own name uses. A stacked formula (a fraction,
// an indexed root) keeps the characters it shows: its linear form does not hold the shown text,
// which WCAG 2.5.3 wants in a link's label.
func (p *Paper) formulaLinkName(span *paperdoc.Span, shown string) string {
	if kind, fixed := p.referenceKind(span.LinkLabel, *span.LinkTarget); fixed && kind == "Equation" {
		math := p.spanMath(span)
		if name := mathexport.AltText(math); name != "" && !slices.ContainsFunc(math.Descendants(), stacked) {
			return name
		}
	}
	return linkName(shown, "#"+*span.LinkTarget)
}

// stacked is whether an element sets one part above or before another out of reading order.
func stacked(element *mathexport.Node) bool {
	return element.Name == "mfrac" || element.Name == "mroot"
}

// equationWord is a printed tag that says it names an equation itself ("Eq. A", "(Eqn 2)").
var equationWord = regexp.MustCompile(`(?i)^\(?(eq|eqn|equation)s?($|[^\p{L}])`)

// equationName names a display by its tags, never empty: the one label cell, or all of several in
// order, else the text beside the formula (a tag, with or without parentheses), else "Equation".
func equationName(cells []string, beside string) string {
	if len(cells) > 1 {
		return "Equations " + strings.Join(cells, ", ")
	}
	if len(cells) == 1 {
		beside = cells[0]
	}
	// Punctuation that ends the formula is no part of the tag.
	tag := strings.Join(strings.Fields(strings.TrimLeft(strings.TrimSpace(beside), ".,;:")), " ")
	tag = strings.NewReplacer("( ", "(", " )", ")").Replace(tag)
	switch {
	case tag == "" || tag == "()":
		return "Equation"
	case equationWord.MatchString(tag):
		return tag
	}
	return "Equation " + tag
}

// equationTarget is whether a verified label targets the display or a row of its formula.
func (p *Paper) equationTarget(identifier string, node *paperdoc.Node) bool {
	return p.focusTarget(identifier) || slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool {
		return span.Type == "math" && span.Node != nil && slices.ContainsFunc(p.node(*span.Node).Children, p.focusTarget)
	})
}

// tagParts are the printing label cells of a display's formulas (align, gather and multline rows)
// and the text beside them, where a symbol tag is split around an inline formula. Math in a tag
// reads in its linear text alternative, so a fraction or script keeps its meaning.
func (p *Paper) tagParts(node *paperdoc.Node) (cells []string, beside string) {
	var text strings.Builder
	for _, span := range node.Content {
		switch {
		case span.Type == "text" && span.Text != nil:
			text.WriteString(*span.Text)
		case span.Type == "math" && span.Node != nil:
			math := mathexport.ParsePaper(mustString(p.node(*span.Node).MathML, "mathml"))
			if math.Get("display") != "block" {
				text.WriteString(mathexport.AltText(math))
				continue
			}
			cells = append(cells, labelCells(math)...)
		}
	}
	return cells, text.String()
}

// labelCells are the text alternatives of a formula's equation-label cells that print something.
func labelCells(math *mathexport.Node) []string {
	var cells []string
	for _, cell := range math.Descendants() {
		if cell.Name != "mtd" || cell.Get("intent") != ":equation-label" {
			continue
		}
		if text := mathexport.AltText(cell); text != "" {
			cells = append(cells, text)
		}
	}
	return cells
}
