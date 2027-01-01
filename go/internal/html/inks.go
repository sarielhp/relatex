package html

import (
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// inkColor is a paint color as CSS: the text paint is the theme's ink (the light theme's ink
// is that paint), a declared ink of the document is its custom property (inksCSS: itself or its
// recorded adjustment in the light theme, raised to the contrast it needs in the dark one), any
// other color stays itself.
func (p *Paper) inkColor(color string) string {
	if p.declaredInks == nil {
		p.declaredInks = map[string]bool{}
		for _, ink := range declaredInks(p.doc) {
			p.declaredInks[ink] = true
		}
	}
	if p.fill != "" {
		return p.fillInkColor(color)
	}
	// Black, however it is spelled (a table's paint is recorded as #000000), is the page's own ink.
	if color == textPaintColor || strings.EqualFold(color, "#000000") {
		return "var(--ink)"
	}
	if p.declaredInks[color] {
		return "var(--ink-" + strings.TrimPrefix(color, "#") + ")"
	}
	return color
}

// inks are the document's text inks (decision 070), #rrggbb.
func inks(doc *paperdoc.Document) []string {
	if doc == nil {
		return nil
	}
	paint, ok := doc.Extra["text_paint"].(map[string]any)
	if !ok {
		return nil
	}
	values := []string{}
	list, _ := paint["inks"].([]any) // a paint without colored text declares no inks
	for _, value := range list {
		values = append(values, toS(value))
	}
	return values
}

// declaredInks are the inks the page declares as custom properties: the text paint's inks and
// every color of a text span, sorted.
func declaredInks(doc *paperdoc.Document) []string {
	set := map[string]bool{}
	for _, ink := range inks(doc) {
		set[ink] = true
	}
	if doc != nil && doc.Nodes != nil {
		for ink := range contrast.InksOf(doc) {
			set[ink] = true
		}
	}
	values := make([]string, 0, len(set))
	for ink := range set {
		values = append(values, ink)
	}
	sort.Strings(values)
	return values
}

// inksCSS declares the document's inks. The light theme shows the PDF's colors, except an ink
// whose adjustment for contrast the document records (§7.4 decision 1); the dark theme shows each
// ink raised by the smallest lightness change that reads at 4.5:1 on its backgrounds.
func inksCSS(doc *paperdoc.Document) string {
	values := declaredInks(doc)
	darkFills, lightFills, fillRules := fillInksCSS(doc)
	if len(values) == 0 && darkFills == "" {
		return ""
	}
	backgrounds := map[string][]string{}
	if doc != nil && doc.Nodes != nil {
		backgrounds = contrast.InksOf(doc)
	}
	recorded := contrast.RecordedOf(doc)
	hidden := map[string]bool{}
	if doc != nil && doc.Nodes != nil {
		hidden = contrast.HiddenOf(doc)
	}
	var dark, light strings.Builder
	dark.WriteString(darkFills)
	light.WriteString(lightFills)
	for _, ink := range values {
		name := "--ink-" + strings.TrimPrefix(ink, "#")
		shownDark := contrast.Dark.Shown(ink, contrast.PageKinds(backgrounds[ink]))
		if hidden[ink] {
			shownDark = "transparent" // the author hid it: invisible in both themes
		}
		dark.WriteString(name + ": " + shownDark + "; ")
		shown := ink
		if adjusted, ok := recorded[ink]; ok {
			shown = adjusted
		}
		light.WriteString(name + ": " + shown + "; ")
	}
	return ":root { " + dark.String() + "}\n:root[data-theme=\"light\"] { " + light.String() + "}\n" +
		"@media (prefers-color-scheme: light) { :root:not([data-theme=\"dark\"]) { " + light.String() + "} }\n" + fillRules
}

// hiddenText marks a text the author hid (an ink invisible on the PDF page, contrast.HiddenOf) as
// hidden from assistive technology too: the page keeps it invisible, as the PDF does.
func (p *Paper) hiddenText(html, color string) string {
	if color == "" || p.fill != "" { // text on an author's fill is painted: never hidden
		return html
	}
	if !p.hidden(color) {
		return html
	}
	// a link inside hidden text leaves the tab order too: hidden content holds nothing focusable
	// (WCAG 4.1.2, axe aria-hidden-focus)
	html = strings.ReplaceAll(html, "<a ", "<a tabindex=\"-1\" ")
	return strings.Replace(html, "data-kind=", "aria-hidden=\"true\" data-kind=", 1)
}

// hidden is whether a colour is one the author hid text in.
func (p *Paper) hidden(color string) bool {
	if p.hiddenInks == nil {
		p.hiddenInks = map[string]bool{}
		if p.doc != nil && p.doc.Nodes != nil {
			p.hiddenInks = contrast.HiddenOf(p.doc)
		}
	}
	return p.hiddenInks[color]
}

// mathInk is inkColor for a part of a formula, "" for one shown in the text's colour: a hidden ink on the page's paper,
// as whether something the document does not record is painted behind the formula is not known (on an author's fill the
// ink is painted), and every ink in Markdown, which has no stylesheet to name it.
func (p *Paper) mathInk(color string) string {
	if p.pixelTables || p.fill == "" && p.hidden(color) {
		return ""
	}
	return p.inkColor(color)
}
