package html

import (
	"maps"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// spans writes a content list, each span knowing the author's fill behind it (contrast.BehindSpans,
// decision 099): text on a fill takes its colour against the fill, not against the theme's page.
// A table's cells are lists of their own: innermost first, on their own colortbl fill
// (contrast.CellFillOf, set in cellFill by cellContent), else the fill of the cell around their
// table, else the page's canvas (decision 107). A fill rule is marked (data-fill-box) so the
// stylesheet paints it with its theme's counterpart (fillInksCSS).
func (p *Paper) spans(content []*paperdoc.Span) string {
	outer := p.fill
	defer func() { p.fill = outer }()
	outerPrevious := p.previous
	defer func() { p.previous = outerPrevious }()
	base := p.cellFill
	if base == "" {
		base = contrast.CanvasOf(p.doc)
	}
	fills, rules := contrast.BehindSpansOn(content, base, p.pdfBackdrops()), contrast.BehindSpans(content)
	title := p.runin
	p.runin = runinTitle{}
	var builder strings.Builder
	previous := ""
	joins := joinRun{kept: p.identityKept, boundary: title.spans}
	for index, span := range content {
		builder.WriteString(title.edge(index))
		p.fill = fills[index]
		p.previous = previous
		if span.Type == "table_grid" {
			p.fill = base // a table starts on the list's base, not on a fill rule before it (099)
		}
		html := p.renderJoinedSpan(content, index, &joins, base, rules[index])
		previous = ""
		if span.Type == "text" && span.Text != nil {
			previous = *span.Text
		}
		builder.WriteString(p.withIndexAnchors(html, span))
	}
	if joins.open {
		builder.WriteString("</span>")
		joins.open = false
	}
	builder.WriteString(title.edge(len(content)))
	return builder.String()
}

func (p *Paper) renderJoinedSpan(content []*paperdoc.Span, index int, joins *joinRun, base, rule string) string {
	span := content[index]
	html, split := joins.text(content, index, func(piece string, cont bool) string {
		part := p.renderSpan(spanWithText(span, piece))
		if cont {
			part = strings.Replace(part, "data-kind=", "data-join-cont data-kind=", 1)
		}
		return part
	})
	if !split {
		html = p.renderSpan(span)
	}
	if span.Type == "math" {
		html = joins.formula(content, index, html)
	}
	if fill := contrast.FillOfSpan(span); fill != "" {
		html = strings.Replace(html, `data-kind="rule"`, `data-kind="rule" data-fill-box="`+strings.TrimPrefix(fill, "#")+`"`, 1)
	}
	if p.fill != base && rule == "" && span.Type != "table_grid" {
		// on a fill the PDF paints in its picture, not in a rule of the list: the span paints it (113)
		mark := "data-fill-box=\"" + strings.TrimPrefix(p.fill, "#") + "\" data-kind="
		if split {
			html = strings.ReplaceAll(html, "data-kind=", mark) // each piece paints on the fill
		} else {
			html = strings.Replace(html, "data-kind=", mark, 1)
		}
	}
	return html
}

// pdfBackdrops are the document's backdrops, read once.
func (p *Paper) pdfBackdrops() contrast.Backdrops {
	if p.backdrops == nil {
		backdrops := contrast.DocumentBackdropsOf(p.doc)
		p.backdrops = &backdrops
	}
	return *p.backdrops
}

// textMarks marks a text span: the author hid it (hiddenText), or, uncoloured on a fill, names
// that fill (data-fill), whose stylesheet rule gives it the fill's black: the dark theme's ink
// would otherwise be a light one on the author's light fill. The mark is no inline colour, which
// the browser inventory would read as the span's own.
func (p *Paper) textMarks(html, color string) string {
	if color != "" || p.fill == "" {
		return p.hiddenText(html, color)
	}
	return strings.Replace(html, "data-kind=", "data-fill=\""+strings.TrimPrefix(p.fill, "#")+"\" data-kind=", 1)
}

// fillInkColor is inkColor on the fill behind the span: a declared ink as its custom property on
// that fill, black as the fill's own ink property.
func (p *Paper) fillInkColor(color string) string {
	fill := strings.TrimPrefix(p.fill, "#")
	if color == textPaintColor || strings.EqualFold(color, "#000000") {
		return "var(--ink-on-" + fill + ")"
	}
	if p.declaredInks[color] {
		return "var(--ink-" + strings.TrimPrefix(color, "#") + "-on-" + fill + ")"
	}
	return color
}

// darkInk is the dark theme's --ink (darkTheme).
const darkInk = "#e9e6df"

// fillInksCSS are the declarations of the fills and the inks on them (decision 099). The light
// theme paints a fill in the author's colour and shows an ink on it as itself or its recorded
// adjustment against the fill; the PDF's black there is the theme's ink, the PDF's paint. The
// dark theme paints a light fill as a dark box of its hue (contrast.DarkFill) and shows each ink
// on it, black as the theme's ink, lightened to read on that box and on the page around it.
// rules give the marked fills (spans) and uncoloured spans on them (textMarks) those colours.
func fillInksCSS(doc *paperdoc.Document) (dark, light, rules string) {
	if doc == nil || doc.Nodes == nil {
		return "", "", ""
	}
	recorded := contrast.RecordedOf(doc)
	var darkInks, lightInks, marked strings.Builder
	inks := contrast.InksOf(doc)
	for _, ink := range slices.Sorted(maps.Keys(inks)) {
		color, _ := contrast.Parse(ink)
		for _, fill := range contrast.FillsOf(inks[ink]) {
			name := "--ink-" + strings.TrimPrefix(ink, "#") + "-on-" + strings.TrimPrefix(fill, "#")
			shown := ink
			if adjusted, ok := recorded[contrast.Context(ink, fill)]; ok {
				shown = adjusted
			}
			background, _ := contrast.Parse(fill)
			darkInks.WriteString(name + ": " + contrast.OnDarkFill(color, background).Hex() + "; ")
			lightInks.WriteString(name + ": " + shown + "; ")
		}
	}
	themeInk, _ := contrast.Parse(darkInk)
	for _, fill := range contrast.FillsOfDocument(doc) {
		hex := strings.TrimPrefix(fill, "#")
		background, _ := contrast.Parse(fill)
		darkInks.WriteString("--fill-" + hex + ": " + contrast.DarkFill(background).Hex() + "; --ink-on-" + hex + ": " +
			contrast.OnDarkFill(themeInk, background).Hex() + "; ")
		lightInks.WriteString("--fill-" + hex + ": " + fill + "; --ink-on-" + hex + ": var(--ink); ")
		marked.WriteString("[data-fill-box=\"" + hex + "\"] { background: var(--fill-" + hex + ") !important; }\n" +
			"[data-fill=\"" + hex + "\"] { color: var(--ink-on-" + hex + "); }\n")
	}
	if canvas := strings.TrimPrefix(contrast.CanvasOf(doc), "#"); canvas != "" {
		// the canvas is behind the text and its structures, which paint no tint of their own (decision 107)
		marked.WriteString("main, main .theorem, main .proof { background: var(--fill-" + canvas + "); }\n")
		canvasMuted(canvas, &darkInks, &lightInks, &marked)
	}
	return darkInks.String(), lightInks.String(), marked.String()
}

// themeMuted are the themes' --muted colours (lightTheme, darkTheme).
const (
	lightMuted = "#5c5f66"
	darkMuted  = "#a8a59e"
)

// canvasMuted gives the page's own muted text inside main, the figure descriptions' summaries, a
// colour that reads on the canvas behind it (decision 099, 107): the light theme's muted grey moved
// the smallest step toward the extreme that contrasts more with the canvas, the dark theme's as
// OnDarkFill moves an ink. The summary is the product's text, so no recorded adjustment holds it.
func canvasMuted(canvas string, dark, light, rules *strings.Builder) {
	fill, valid := contrast.Parse("#" + canvas)
	if !valid {
		return
	}
	muted, _ := contrast.Parse(lightMuted)
	onLight := contrast.Adjust(muted, []contrast.RGB{fill}, contrast.TextRatio, contrast.LightensOn(fill))
	mutedDark, _ := contrast.Parse(darkMuted)
	light.WriteString("--muted-on-canvas: " + onLight.Hex() + "; ")
	dark.WriteString("--muted-on-canvas: " + contrast.OnDarkFill(mutedDark, fill).Hex() + "; ")
	rules.WriteString("main .long-description summary { color: var(--muted-on-canvas); }\n")
}

// cellContent writes a rich table cell's content on the cell's colortbl fill (contrast.CellFillOf),
// or on the fill of the cell around its table, and returns with it the attribute that marks the
// cell as a fill box (data-fill-box, painted by fillInksCSS's rule in each theme), "" for a cell
// without a fill of its own.
func (p *Paper) cellContent(cell *paperdoc.Cell) (content, fillBox string) {
	outer := p.cellFill
	defer func() { p.cellFill = outer }()
	fill := contrast.CellFillOf(cell)
	if fill != "" {
		p.cellFill = fill
		fillBox = "data-fill-box=\"" + strings.TrimPrefix(fill, "#") + "\" "
	}
	if cell.Children != nil {
		return p.cellBlocks(cell), fillBox
	}
	return p.spans(cell.Content), fillBox
}
