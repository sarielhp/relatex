package epub

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/links"
	"github.com/sarielhp/relatex/internal/pagetree"
)

// Adjustments count the changes that make the page valid EPUB 3 content where the browser page
// relies on more than EPUB's schemas allow; each keeps what a reader sees.
type Adjustments struct {
	// IntentsAsData: MathML 4 intent and arg attributes, which the MathML 3 of EPUB 3 does not have
	// (epubcheck: RSC-005), kept as data-intent and data-arg, which it accepts (decision 109).
	// Reading systems speak the formula from its markup, as before; the author's meaning stays in the
	// package for a reading system or a later EPUB that reads MathML 4.
	IntentsAsData int
	// ColorsAsStyle: a MathML color the MathML 3 schema does not accept (currentColor), written as
	// the CSS it means.
	ColorsAsStyle int
	// FencesAsData: fence and symmetric on mo (MathML 3 core has neither; epubcheck: RSC-005), kept as
	// data-fence and data-symmetric.
	FencesAsData int
	// CaptionsAsDivisions: a figure caption between the figure's other blocks, where HTML allows a
	// caption only first or last, kept in place as a division of class figcaption.
	CaptionsAsDivisions int
}

// mathColor is a color value of MathML 3: #rgb, #rrggbb or one of the HTML 4 color names.
var mathColor = regexp.MustCompile(`(?i)^\s*(#[0-9a-f]{3}([0-9a-f]{3})?|aqua|black|blue|fuchsia|gray|green|lime|maroon|navy|olive|` +
	`purple|red|silver|teal|white|yellow|transparent)\s*$`)

// colorProperties are the CSS properties of MathML's color attributes.
var colorProperties = map[string]string{"mathbackground": "background-color", "mathcolor": "color", "background": "background-color",
	"color": "color"}

// debugAttributes are internal verification/debug attributes stripped from EPUB XHTML to cut bloat.
var debugAttributes = map[string]bool{
	"data-text-style": true,
	"data-grid-meta":  true,
	"data-cell-meta":  true,
	"data-rich-rule":  true,
	"data-width-sp":   true,
	"data-height-sp":  true,
	"data-depth-sp":   true,
	"data-placement":  true,
}

// conform adjusts the page's markup to the content models of EPUB 3 and counts what it changed.
func conform(root *pagetree.Node) Adjustments {
	adjustments := Adjustments{}
	targets := scrollTargets{captions: scrollCaptions{}}
	conformNode(root, surroundings{column: narrowColumn}, &adjustments, targets)
	targets.resolve(root)
	retargetNoteBacklinks(root)
	conformInlineMath(root, narrowColumn)
	return adjustments
}

// conformInlineMath makes wide inline math focusable for keyboard scrolling
// without naming it as a group.
func conformInlineMath(n *pagetree.Node, column int) {
	if n.Name == "" || skipsInlineMath(n) {
		return
	}
	column -= indentOf(n)
	kind, _ := n.Attr("data-kind")
	if n.Name == "span" && kind == "math" && isWide(n, column) && !containsLink(n) {
		focusableInline(n)
		return
	}
	for _, child := range n.Children {
		conformInlineMath(child, column)
	}
}

// skipsInlineMath reports whether n is hidden, already focusable, or scrolls by its own rules.
func skipsInlineMath(n *pagetree.Node) bool {
	ariaHidden, _ := n.Attr("aria-hidden")
	class, _ := n.Attr("class")
	return strings.EqualFold(ariaHidden, "true") || hasAttr(n, "hidden") ||
		class == "display_math" || class == "table-scroll" || n.Name == "a"
}

// containsLink reports whether n or any descendant is a link.
func containsLink(n *pagetree.Node) bool {
	found := false
	n.Walk(func(child *pagetree.Node) {
		if child.Name == "a" {
			found = true
		}
	})
	return found
}

// focusableInline makes an inline math scroll container focusable without adding a role or label.
func focusableInline(span *pagetree.Node) {
	span.SetAttr("tabindex", "0")
}

// surroundings are where conformNode is: in hidden content, in a table's cell, and in a column how many CSS px wide.
type surroundings struct {
	hidden, inCell bool
	column         int
}

// Formula-only table headers can contain nested tables in a hidden visual copy.
// Keep converting that copy, but never put its scroll wrappers in the tab order.
func conformNode(n *pagetree.Node, at surroundings, adjustments *Adjustments, targets scrollTargets) {
	if n.Name == "" {
		return
	}
	stripDebugAttrs(n)
	conformSemantics(n)
	ariaHidden, _ := n.Attr("aria-hidden")
	at.hidden = at.hidden || strings.EqualFold(ariaHidden, "true") || hasAttr(n, "hidden")
	switch n.Name {
	case "a":
		conformOrcidLogo(n)
	case "math":
		n.Walk(func(m *pagetree.Node) { conformMath(m, adjustments) })
	case "figure":
		conformFigure(n, adjustments)
	case "div":
		if !at.hidden {
			conformScroll(n, at, targets)
		}
	}
	at.inCell = at.inCell || n.Name == "td" || n.Name == "th"
	at.column -= indentOf(n)
	for _, child := range n.Children {
		conformNode(child, at, adjustments, targets)
	}
}

// The named ORCID link supplies the logo's alternative. Verify the same
// dimensions as the exporter before debug attributes are stripped on descent.
func conformOrcidLogo(link *pagetree.Node) {
	if len(link.Children) != 1 || !hasAttr(link, "data-external-link") {
		return
	}
	image := link.Children[0]
	alt, present := image.Attr("alt")
	kind, _ := image.Attr("data-kind")
	if image.Name != "img" || kind != "image" || !present || alt != "" || hasAttr(image, "data-undescribed") {
		return
	}
	href, _ := link.Attr("href")
	label, _ := link.Attr("aria-label")
	dim := func(key string) int64 {
		value, _ := image.Attr(key)
		size, _ := strconv.ParseInt(value, 10, 64)
		return size
	}
	if label == links.OrcidName(href) && links.OrcidLogo(href, dim("data-width-sp"), dim("data-height-sp"), dim("data-depth-sp")) {
		setIfAbsent(image, "role", "presentation")
	}
}

func conformScroll(n *pagetree.Node, at surroundings, targets scrollTargets) {
	class, _ := n.Attr("class")
	switch class {
	case "display_math":
		if isWide(n, at.column) {
			focusableDisplay(n)
		}
	case "table-scroll":
		// A repeated row's copy adds no tab stop: the table's first print has it.
		if holdsTableCopy(n) {
			return
		}
		// A named group would replace the cell's contents in its accessible name.
		if at.inCell {
			n.SetAttr("tabindex", "0")
			return
		}
		focusableTableScroll(n, targets.captions)
	}
}

// holdsTableCopy says whether the wrapper scrolls a repeated row's copy of a table.
func holdsTableCopy(wrapper *pagetree.Node) bool {
	return slices.ContainsFunc(wrapper.Children, func(child *pagetree.Node) bool { return hasAttr(child, "data-repeat-of") })
}

func stripDebugAttrs(n *pagetree.Node) {
	if n.Name == "" || len(n.Attrs) == 0 {
		return
	}
	kept := n.Attrs[:0]
	for _, a := range n.Attrs {
		if !debugAttributes[a.Name] {
			kept = append(kept, a)
		}
	}
	n.Attrs = kept
}

// conformSemantics adds EPUB 3 Structural Semantics (epub:type) for popup footnotes, backlinks,
// and bibliography landmarks, matching their DPUB-ARIA roles.
func conformSemantics(n *pagetree.Node) {
	if n.Name == "" {
		return
	}
	role, _ := n.Attr("role")
	noteKind, _ := n.Attr("data-note-kind")
	switch {
	case n.Name == "aside" && noteKind == "endnote":
		setIfAbsent(n, "epub:type", "endnote")
	case n.Name == "a" && isNoteRef(n, role):
		setIfAbsent(n, "epub:type", "noteref")
		setIfAbsent(n, "role", "doc-noteref")
	case n.Name == "aside" && isFootnote(n, role):
		setIfAbsent(n, "epub:type", "footnote")
		setIfAbsent(n, "role", "doc-footnote")
	case n.Name == "a" && (hasAttr(n, "data-note-backref") || hasAttr(n, "data-citation-backref")):
		setIfAbsent(n, "epub:type", "backlink")
		setIfAbsent(n, "role", "doc-backlink")
	case role == "doc-bibliography":
		setIfAbsent(n, "epub:type", "bibliography")
	}
}

func isNoteRef(n *pagetree.Node, role string) bool {
	kind, _ := n.Attr("data-kind")
	return kind == "note_reference" || role == "doc-noteref"
}

func isFootnote(n *pagetree.Node, role string) bool {
	return role == "doc-footnote" || (hasAttr(n, "data-note") && role != "note")
}

func hasAttr(n *pagetree.Node, name string) bool {
	_, ok := n.Attr(name)
	return ok
}

func setIfAbsent(n *pagetree.Node, name, value string) {
	if existing, _ := n.Attr(name); existing == "" {
		n.SetAttr(name, value)
	}
}

func conformMath(n *pagetree.Node, adjustments *Adjustments) {
	kept := n.Attrs[:0]
	style := []string{}
	for _, a := range n.Attrs {
		property, isColor := colorProperties[a.Name]
		switch {
		case a.Name == "intent" || a.Name == "arg":
			kept = append(kept, pagetree.Attribute{Name: "data-" + a.Name, Value: a.Value})
			if a.Name == "intent" {
				adjustments.IntentsAsData++
			}
			if n.Name == "mtd" && a.Value == ":equation-label" {
				keepParentheses(n)
			}
		case a.Name == "fence" || a.Name == "symmetric":
			kept = append(kept, pagetree.Attribute{Name: "data-" + a.Name, Value: a.Value})
			adjustments.FencesAsData++
		case isColor && !mathColor.MatchString(a.Value):
			style = append(style, property+":"+a.Value)
			adjustments.ColorsAsStyle++
		default:
			kept = append(kept, a)
		}
	}
	n.Attrs = kept
	if len(style) == 0 {
		return
	}
	if existing, _ := n.Attr("style"); existing != "" {
		style = append([]string{strings.TrimSuffix(existing, ";")}, style...)
	}
	n.SetAttr("style", strings.Join(style, ";"))
}

// integerLabel is the text of a cell that numbers an equation with an integer alone.
var integerLabel = regexp.MustCompile(`^\(\d+\)$`)

// keepParentheses keeps a number "(1)" apart from its formula where the reader ignores data-intent: MathCAT reads the
// text "(1)" as a number in parentheses, says "1" alone, and the formula "... s sub n dot" ends in "dot 1". With a
// no-break space before it the text is no number and is read as it stands, as "(3.3)" is.
func keepParentheses(cell *pagetree.Node) {
	cell.Walk(func(n *pagetree.Node) {
		if n.Name == "mtext" && len(n.Children) == 1 && integerLabel.MatchString(n.Children[0].Text) {
			n.Children[0].Text = "\u00a0" + n.Children[0].Text
		}
	})
}

// conformFigure keeps one caption of a figure as figcaption where HTML allows it, the figure's
// first or last element.
func conformFigure(figure *pagetree.Node, adjustments *Adjustments) {
	elements := []*pagetree.Node{}
	for _, child := range figure.Children {
		if child.Name != "" {
			elements = append(elements, child)
		}
	}
	kept := false
	for index, child := range elements {
		if child.Name != "figcaption" {
			continue
		}
		if !kept && (index == 0 || index == len(elements)-1) {
			kept = true
			continue
		}
		child.Name = "div"
		class, _ := child.Attr("class")
		child.SetAttr("class", strings.TrimSpace(class+" figcaption"))
		// The figure names its caption, so a screen reader announces it with the figure.
		// A figure the writer made a plain group names its caption at its table (decision 183).
		if id, ok := child.Attr("id"); ok {
			_, grouped := figure.Attr("role")
			if _, named := figure.Attr("aria-labelledby"); !named && !grouped {
				figure.SetAttr("aria-labelledby", id)
			}
		}
		adjustments.CaptionsAsDivisions++
	}
}

// focusableDisplay makes a wide display formula a group the keyboard reaches and scrolls (WCAG 2.1.1,
// scrollable-region-focusable): by the name the HTML writer gave a referenced equation, else "Equation (3)" by its
// number, else "Display formula". The name does not say "scrollable", as preview.js does of one it measured: in a
// reader wider than narrowColumn the formula may fit.
func focusableDisplay(display *pagetree.Node) {
	name, ok := display.Attr("aria-label")
	if !ok {
		name = displayName(display)
	}
	display.SetAttr("tabindex", "0")
	display.SetAttr("role", "group") // not a region: unnumbered displays would be many landmarks of one name
	display.SetAttr("aria-label", name)
}

// displayName is the name of a display the HTML writer left unnamed.
func displayName(display *pagetree.Node) string {
	name := "Display formula"
	for _, child := range display.Children {
		if kind, _ := child.Attr("data-kind"); kind == "text" {
			if number := strings.TrimSpace(child.TextContent()); number != "" {
				name = "Equation " + number
			}
		}
	}
	if name == "Display formula" {
		if number := equationLabel(display); number != "" {
			name = "Equation " + number
		}
	}
	return name
}

// A nowrap span can join the printed tag to its formula. Do not read
// adjacent punctuation as a number.
var joinedEquationTag = regexp.MustCompile(`^\([A-Za-z0-9][A-Za-z0-9.:-]*\)$`)

func joinedEquationNumber(display *pagetree.Node) string {
	number, count := "", 0
	for _, child := range display.Children {
		if !hasAttr(child, "data-join") {
			continue
		}
		for _, span := range child.Children {
			if kind, _ := span.Attr("data-kind"); kind == "text" {
				number = strings.TrimSpace(span.TextContent())
				count++
			}
		}
	}
	if count == 1 && joinedEquationTag.MatchString(number) {
		return number
	}
	return ""
}

// Read before conformMath turns intent into data-intent. A multirow
// display with several labels has no single number for the whole group.
func equationLabel(display *pagetree.Node) string {
	if tag := joinedEquationNumber(display); tag != "" {
		return tag
	}
	number, count := "", 0
	display.Walk(func(n *pagetree.Node) {
		if intent, _ := n.Attr("intent"); n.Name == "mtd" && intent == ":equation-label" {
			number = strings.TrimSpace(n.TextContent())
			count++
		}
	})
	if count == 1 {
		return number
	}
	return ""
}

// Captions may follow the table. Resolve all outstanding references in
// one pass before splitting the page into spine documents.
type scrollCaptions map[string][]*pagetree.Node

type scrollTargets struct {
	captions scrollCaptions
}

func (targets scrollTargets) resolve(root *pagetree.Node) {
	if len(targets.captions) == 0 {
		return
	}
	root.Walk(func(n *pagetree.Node) {
		id, _ := n.Attr("id")
		for _, wrapper := range targets.captions[id] {
			if name := strings.Join(strings.Fields(n.TextContent()), " "); name != "" {
				wrapper.SetAttr("aria-label", name+", scrollable")
			}
		}
	})
}

// focusableTableScroll names a scrollable table wrapper as a keyboard-reachable group in EPUB
// (which holds no script), satisfying WCAG 2.1.1 / DAISY Ace scrollable-region-focusable.
func focusableTableScroll(wrapper *pagetree.Node, captions scrollCaptions) {
	name := "Table"
	for _, child := range wrapper.Children {
		if child.Name != "table" {
			continue
		}
		if label, ok := child.Attr("aria-label"); ok && strings.TrimSpace(label) != "" {
			name = strings.TrimSpace(label)
			break
		}
		seenHeading := false
		child.Walk(func(node *pagetree.Node) {
			if node.Name != "th" || seenHeading {
				return
			}
			seenHeading = true
			if text := strings.Join(strings.Fields(node.TextContent()), " "); text != "" {
				name = "Table: " + text
			}
		})
		ref, _ := child.Attr("aria-labelledby")
		if ids := strings.Fields(ref); len(ids) == 1 {
			captions[ids[0]] = append(captions[ids[0]], wrapper)
		}
		break
	}
	wrapper.SetAttr("tabindex", "0")
	wrapper.SetAttr("role", "group")
	wrapper.SetAttr("aria-label", name+", scrollable")
}
