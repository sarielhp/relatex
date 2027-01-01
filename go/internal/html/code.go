package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// codeCSS sets a listing as its PDF prints it: the lines' own text styles name the font, so the
// user agent's monospace for pre and code is not imposed, and a long line wraps instead of
// scrolling the page sideways. The strips of colour behind the lines are as wide as printed, and that of a line TeX broke begins in
// the middle of it: they end at the edge of the listing (papers3/0639). Numbers left of the lines have 4rem of room.
const codeCSS = `pre.code { font: inherit; margin: 1rem 0 1rem -4rem; padding-left: 4rem; overflow-x: clip; white-space: pre-wrap; }
pre.code > code { font: inherit; }
` + codeFrameCSS

// stripSlackSP is how much two strips of one panel may differ in width.
const stripSlackSP = 65536

// codeNode is a listing (decision 120): one pre whose lines are its paragraph blocks, each a code
// element, separated by line breaks. The lines keep the text the PDF prints (line numbers too).
// A float the page break placed between two lines (a table or figure printed where the listing
// continues) is a child too: the listing is then a div of one pre per run of lines, the float
// written between them where it stands. Anything else in a listing is a fault of the reading, which the
// model reports (code.foreign_block); it is written in the same way, so that no content is lost.
func (p *Paper) codeNode(identifier string, node *paperdoc.Node) string {
	outerCode := p.inCode
	p.inCode = true
	defer func() { p.inCode = outerCode }()
	panel := p.codeLook(identifier, node)
	runs := [][]string{{}}
	others := []string{}
	for _, id := range node.Children {
		line := p.node(id)
		if line.Type != "paragraph" {
			others = append(others, p.RenderNode(id))
			runs = append(runs, []string{})
			continue
		}
		runs[len(runs)-1] = append(runs[len(runs)-1], p.withLongDescriptions(func() string {
			return "<code id=\"" + id + "\" data-block=\"paragraph\" class=\"code-line\"" + p.pieceAttr(id) + ">" +
				p.spans(p.frameRules(id, line.Content)) + "</code>"
		}))
	}
	if len(others) == 0 {
		return "<pre id=\"" + identifier + "\" data-structure=\"code\" class=\"code\"" + panel + ">" + p.joinLines(runs[0]) + "</pre>"
	}
	var builder strings.Builder
	builder.WriteString("<div id=\"" + identifier + "\" data-structure=\"code\" class=\"code-split\">")
	for index, run := range runs {
		if len(run) > 0 {
			builder.WriteString("<pre class=\"code\"" + panel + ">" + p.joinLines(run) + "</pre>")
		}
		if index < len(others) {
			builder.WriteString(others[index])
		}
	}
	builder.WriteString("</div>")
	return builder.String()
}

// joinLines puts the lines under each other; one that holds only the line over or under the listing takes no room.
func (p *Paper) joinLines(lines []string) string {
	var builder strings.Builder
	pieces := func(line string) bool {
		tag, _, _ := strings.Cut(line, ">")
		return strings.Contains(tag, onlyPieces)
	}
	for at, line := range lines {
		if at > 0 && !pieces(line) && !pieces(lines[at-1]) {
			builder.WriteString("\n")
		}
		builder.WriteString(line)
	}
	return builder.String()
}

// codeLook are the attributes for the frame of a listing and its panel, which fills the frame.
func (p *Paper) codeLook(id string, node *paperdoc.Node) string {
	fill, look := p.codePanel(node), ""
	attr, style := p.codeFrameAttr(id)
	if fill != "" {
		look = "background:" + fill + " content-box;"
	}
	if fill != "" && attr != "" {
		look += "--frame-fill:" + fill + ";"
	}
	if look += style; look == "" {
		return attr
	}
	return attr + ` style="` + strings.TrimSuffix(look, ";") + `"`
}

// codePanel is the colour of a listing that print sets on one even colour (listings' backgroundcolor). TeX paints it as a strip behind every line,
// as high as the printed line and as wide as the printed column: on the page, whose lines stand further apart and are longer, they were
// stripes of different length (papers4/1024). The listing has the colour itself, right of the room for its numbers; the strips stay.
func (p *Paper) codePanel(node *paperdoc.Node) string {
	ground := p.codeGround(node)
	if ground == "" || ground == contrast.CanvasOf(p.doc) {
		return ""
	}
	return "var(--fill-" + strings.TrimPrefix(ground, "#") + ",transparent)"
}

// codeGround is the one colour behind all lines of a listing: each line has a strip of it as wide as the widest. Narrower ones of the same
// colour fill the room between it and the frame of listings; strips of another colour are \colorbox in a line.
func (p *Paper) codeGround(node *paperdoc.Node) string {
	var lines [][]*paperdoc.Span
	color, widest := "", int64(0)
	for _, id := range node.Children {
		if p.node(id).Type != "paragraph" || frameEdge(p.node(id).Content) {
			continue
		}
		own := codeStrips(p.node(id).Content)
		for _, strip := range own {
			if *strip.WidthSP > widest {
				color, widest = *strip.Color, *strip.WidthSP
			}
		}
		lines = append(lines, own)
	}
	for _, own := range lines {
		if !slices.ContainsFunc(own, func(strip *paperdoc.Span) bool {
			return *strip.Color == color && widest-*strip.WidthSP <= stripSlackSP
		}) {
			return ""
		}
	}
	return color
}

// codeStrips are the strips of colour TeX painted behind a line, one for each line it broke it into; the upright ones are the shadow of a frame.
func codeStrips(content []*paperdoc.Span) []*paperdoc.Span {
	var strips []*paperdoc.Span
	for _, span := range content {
		if span.WidthSP != nil && !lineSide(span) && (contrast.FillOfSpan(span) != "" || leftStrip(span)) {
			strips = append(strips, span)
		}
	}
	return strips
}

// leftStrip tells a strip of colour that begins left of the lines, in a frame that reaches further left (framexleftmargin).
func leftStrip(span *paperdoc.Span) bool {
	across, piece := framePiece(span)
	return piece && across && span.Color != nil && spanDim(span.MarginLeftSP, span.Extra, "margin_left_sp") < 0 &&
		spanDim(span.HeightSP, span.Extra, "height_sp") > 0 && spanDim(span.DepthSP, span.Extra, "depth_sp") > 0
}
