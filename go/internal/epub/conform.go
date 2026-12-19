package epub

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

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

// wideDisplayThreshold is the estimated horizontal width (in characters) above which a display
// equation is marked focusable for keyboard scrolling in EPUB (which holds no script).
const wideDisplayThreshold = 40

// conform adjusts the page's markup to the content models of EPUB 3 and counts what it changed.
func conform(root *pagetree.Node) Adjustments {
	adjustments := Adjustments{}
	targets := scrollTargets{captions: scrollCaptions{}, rows: map[string]*pagetree.Node{}}
	conformNode(root, false, false, &adjustments, targets)
	targets.resolve(root)
	return adjustments
}

// Formula-only table headers can contain nested tables in a hidden visual copy.
// Keep converting that copy, but never put its scroll wrappers in the tab order.
func conformNode(n *pagetree.Node, hidden, inCell bool, adjustments *Adjustments, targets scrollTargets) {
	if n.Name == "" {
		return
	}
	stripDebugAttrs(n)
	conformSemantics(n)
	ariaHidden, _ := n.Attr("aria-hidden")
	hidden = hidden || strings.EqualFold(ariaHidden, "true") || hasAttr(n, "hidden")
	switch n.Name {
	case "a":
		conformOrcidLogo(n)
	case "math":
		n.Walk(func(m *pagetree.Node) { conformMath(m, adjustments) })
	case "figure":
		conformFigure(n, adjustments)
	case "div":
		if !hidden {
			conformScroll(n, inCell, targets)
		}
	}
	inCell = inCell || n.Name == "td" || n.Name == "th"
	for _, child := range n.Children {
		conformNode(child, hidden, inCell, adjustments, targets)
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

func conformScroll(n *pagetree.Node, inCell bool, targets scrollTargets) {
	class, _ := n.Attr("class")
	switch class {
	case "display_math":
		targets.indexRow(n)
		if isWideDisplay(n) {
			focusableDisplay(n)
		}
	case "table-scroll":
		// A named group would replace the cell's contents in its accessible name.
		if inCell {
			n.SetAttr("tabindex", "0")
			return
		}
		focusableTableScroll(n, targets.captions)
	}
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
	case n.Name == "a" && hasAttr(n, "data-note-backref"):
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

// isWideDisplay estimates whether a display formula may overflow a narrow reading viewport so EPUB
// only puts tabindex="0" on genuinely wide equations rather than flooding Tab order.
func isWideDisplay(display *pagetree.Node) bool {
	wide := false
	display.Walk(func(n *pagetree.Node) {
		if wide {
			return
		}
		if n.Name == "mpadded" && widePadding(n) {
			wide = true
			return
		}
		if n.Name == "mtr" && rowColumns(n) >= 4 {
			wide = true
			return
		}
		if n.Name == "math" && estimatedMathWidth(n) > wideDisplayThreshold {
			wide = true
		}
	})
	return wide
}

// A positioned formula can reserve a full line even for one glyph. Its explicit
// MathML width in points can exceed a 320 CSS pixel viewport (240pt).
func widePadding(n *pagetree.Node) bool {
	raw, _ := n.Attr("width")
	value, ok := strings.CutSuffix(strings.TrimSpace(raw), "pt")
	if !ok {
		return false
	}
	points, err := strconv.ParseFloat(value, 64)
	return err == nil && points >= 240
}

func rowColumns(row *pagetree.Node) int {
	cols := 0
	for _, cell := range row.Children {
		if cell.Name != "mtd" {
			continue
		}
		span := 1
		if raw, ok := cell.Attr("columnspan"); ok {
			if parsed, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && parsed > 0 {
				span = parsed
			}
		}
		cols += span
	}
	return cols
}

func estimatedMathWidth(n *pagetree.Node) int {
	switch n.Name {
	case "annotation", "annotation-xml":
		return 0
	case "mi", "mn", "mo", "mtext", "ms":
		return utf8.RuneCountInString(strings.TrimSpace(n.TextContent()))
	case "mspace":
		return 1
	case "mfrac", "mover", "munder", "munderover":
		widest := 0
		for _, child := range n.Children {
			widest = max(widest, estimatedMathWidth(child))
		}
		return widest
	case "msub", "msup", "msubsup":
		return scriptWidth(n.Children)
	case "mtr":
		return sumChildWidths(n.Children, 2)
	default:
		return sumChildWidths(n.Children, 0)
	}
}

func scriptWidth(children []*pagetree.Node) int {
	elements := make([]*pagetree.Node, 0, len(children))
	for _, child := range children {
		if child.Name != "" {
			elements = append(elements, child)
		}
	}
	if len(elements) == 0 {
		return 0
	}
	script := 0
	for _, child := range elements[1:] {
		script = max(script, estimatedMathWidth(child))
	}
	return estimatedMathWidth(elements[0]) + script
}

func sumChildWidths(children []*pagetree.Node, gap int) int {
	total, count := 0, 0
	for _, child := range children {
		if child.Name == "" {
			continue
		}
		if count > 0 {
			total += gap
		}
		total += estimatedMathWidth(child)
		count++
	}
	return total
}

// focusableDisplay names a wide display formula as a scrollable group the keyboard reaches (WCAG
// 2.1.1, scrollable-region-focusable): "Equation (3)" by its number, else "Display formula", as
// preview.js names the ones that overflow in the browser.
func focusableDisplay(display *pagetree.Node) {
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
	display.SetAttr("tabindex", "0")
	display.SetAttr("role", "group") // not a region: unnumbered displays would be many landmarks of one name
	display.SetAttr("aria-label", name+", scrollable")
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
	rows     map[string]*pagetree.Node
}

// EPUB MathML does not permit tabindex on mtr. A display with just one
// row is an unambiguous HTML focus target. Keep multirow fragments intact.
func (targets scrollTargets) indexRow(display *pagetree.Node) {
	if !hasAttr(display, "id") {
		return
	}
	var rowID string
	rows := 0
	display.Walk(func(n *pagetree.Node) {
		if n.Name == "mtr" {
			rows++
			rowID, _ = n.Attr("id")
		}
	})
	if rows == 1 && rowID != "" {
		targets.rows["#"+rowID] = display
	}
}

func (targets scrollTargets) resolve(root *pagetree.Node) {
	if len(targets.captions) == 0 && len(targets.rows) == 0 {
		return
	}
	root.Walk(func(n *pagetree.Node) {
		id, _ := n.Attr("id")
		if n.Name == "a" {
			href, _ := n.Attr("href")
			if display := targets.rows[href]; display != nil {
				target, _ := display.Attr("id")
				n.SetAttr("href", "#"+target)
				setIfAbsent(display, "tabindex", "-1")
			}
		}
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
