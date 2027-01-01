package pagesetup

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Placed furniture (T3): beamer sets its footline and headline parts in boxes of fixed
// widths across the paper (infolines: author, title and date with the frame number in thirds
// of the paper width, each centred or set right in its box; miniframes: one section name per
// share), not at the text block's edges. The position class alone (furnLineExpr) set those
// parts flush to the block edges, a grid of (1fr, auto, 1fr): slides/0029's foot ran from 9.8
// to 443.7 where LaTeX printed it from 57.8 to 449.1. A recorded slide deck's head and foot
// lines therefore print each segment where LaTeX printed it, read from its recorded extent:
// a left segment by its left edge, a right one by its right edge and a centred one by its
// middle (so a folio's changing width moves only its free edge), each placed on the line with
// that offset from the block's edge or centre. A line holding a segment the writer built (a
// folio alone, furnFolioOnly) has no recorded extent and keeps its class placement.

// furnPlace is the derived text block's sides a recorded deck's lines are placed against.
type furnPlace struct {
	left, right float64
	top         float64 // the top margin, 0 when it is not known
}

// furnStrut gives a placed line, whose parts take no room, the height of a line of text.
const furnStrut = "#hide[A]"

// linesExpr is one class's band lines as a content expression: placed in a recorded deck,
// else by position class (furnLinesExpr).
func (p furnPattern) linesExpr(band string, lines []furnLine) string {
	if p.place == nil {
		return furnLinesAt(p.block.headRoom(band, lines), band, func(line furnLine) string {
			if expr, ok := furnSpreadExpr(line, p.block, p.offset); ok {
				return furnStyled(line, p.body, expr)
			}
			return furnStyled(line, p.body, p.block.fitted(line, furnLineExpr(line, p.offset)))
		})
	}
	return furnLinesAt(p.block.headRoom(band, lines), band, func(line furnLine) string {
		if expr, ok := p.place.lineExpr(line, p.offset); ok {
			return furnStyled(line, p.body, expr)
		}
		return furnSized(line, p.body, p.offset)
	})
}

// lineExpr is the line with each segment placed at its recorded extent; false when a segment
// has none.
func (f furnPlace) lineExpr(line furnLine, offset int) (string, bool) {
	if len(line.segments) == 0 {
		return "", false
	}
	var builder strings.Builder
	builder.WriteString("block(width: 100%)[")
	for _, segment := range line.segments {
		if segment.x1 <= segment.x0 {
			return "", false
		}
		align, dx := f.anchor(segment)
		builder.WriteString("#place(" + align + ", dx: " + furnSignedPoints(dx) + ")[" + furnSegmentText(segment, offset) + "]")
	}
	builder.WriteString(furnStrut + "]")
	return builder.String(), true
}

// anchor is the segment's alignment on the line and its offset from that anchor: the block's
// left edge for a left segment, its right edge for a right one, its centre for a centred one.
// The segment is kept inside the block at its recorded width: nothing the Typst page prints
// may stand past its margins (the overflow invariant, lib/relatex/typst_overflow.rb), where
// beamer's footline spans the paper (slides/0029's frame number ends at 449.1, the block at
// 443.7).
func (f furnPlace) anchor(segment furnSegment) (string, float64) {
	width := min(segment.x1-segment.x0, f.right-f.left)
	switch segment.class {
	case "left":
		return "left", furnClamp(segment.x0, f.left, f.right-width) - f.left
	case "right":
		return "right", furnClamp(segment.x1, f.left+width, f.right) - f.right
	}
	middle := furnClamp(float64((segment.x0+segment.x1)/2), f.left+float64(width/2), f.right-float64(width/2))
	return "center", middle - float64((f.left+f.right)/2)
}

// furnClamp is value within [low, high] (low when the range is empty).
func furnClamp(value, low, high float64) float64 {
	return max(low, min(value, high))
}

// furnSignedPoints is a length in points with two decimals, negative ones kept.
func furnSignedPoints(points float64) string {
	formatted := strconv.FormatFloat(points, 'f', 2, 64)
	formatted = strings.TrimRight(strings.TrimRight(formatted, "0"), ".")
	if formatted == "-0" || formatted == "" {
		formatted = "0"
	}
	return formatted + "pt"
}

// furnLinesExpr is one class's band lines as a Typst content expression, each line at
// its recorded size when that differs from the body size by more than half a point
// (heads are often set smaller: acmart, amsart).
func furnLinesExpr(lines []furnLine, body float64, offset int) string {
	return furnLinesWith(lines, func(line furnLine) string { return furnSized(line, body, offset) })
}

// The head ends above the text by Typst's own distance, this share of the top margin, and its first line needs this
// much of the rest.
const (
	furnHeadAscent = 0.3
	furnFirstLine  = 14.0
)

// headRoom is the lines of a head with their greatest distance cut to what the top margin has room for: LaTeX set
// them down to the title of a page whose text begins lower (papers6/0538's first page: the first line left the paper).
func (f furnPlace) headRoom(band string, lines []furnLine) []furnLine {
	if band != "head" || len(lines) < 2 || f.top <= 0 {
		return lines
	}
	excess := lines[len(lines)-1].base - lines[0].base - (float64((1-furnHeadAscent)*f.top) - furnFirstLine)
	if excess <= 0 {
		return lines
	}
	widest := 1
	for index := range lines[1:] {
		if lines[index+1].base-lines[index].base > lines[widest].base-lines[widest-1].base {
			widest = index + 1
		}
	}
	out := slices.Clone(lines)
	for index := widest; index < len(out); index++ {
		out[index].base -= excess
	}
	return out
}

// furnLinesAt is a band's lines as one content expression, each line's by sized: a head of several lines ends in its
// last line and a foot begins with its first, the others as far from it as LaTeX set them (Springer's template
// notice stands 32pt over the running head, papers3/0707).
func furnLinesAt(lines []furnLine, band string, sized func(furnLine) string) string {
	if len(lines) < 2 || slices.ContainsFunc(lines, func(line furnLine) bool { return line.base == 0 }) {
		return furnLinesWith(lines, sized)
	}
	fixed, edge := 0, "top"
	if band == "head" {
		fixed, edge = len(lines)-1, "bottom"
	}
	var builder strings.Builder
	builder.WriteString("block(width: 100%)[")
	for index, line := range lines {
		if index != fixed {
			builder.WriteString("#place(" + edge + ", dy: " + furnSignedPoints(line.base-lines[fixed].base) + ")[#block(width: 100%)[#" + sized(line) + "]]")
		}
	}
	return builder.String() + "#" + sized(lines[fixed]) + "]"
}

// furnLinesWith is the lines as one content expression, each line's by sized.
func furnLinesWith(lines []furnLine, sized func(furnLine) string) string {
	if len(lines) == 0 {
		return "none"
	}
	if len(lines) == 1 {
		return sized(lines[0])
	}
	parts := make([]string, len(lines))
	for index, line := range lines {
		parts[index] = "#" + sized(line)
	}
	return "block(width: 100%)[" + strings.Join(parts, " \\\n") + "]"
}

// fitted is a line's expression, set smaller by as much as the line is too wide for the block when LaTeX's line leaves
// its block (papers6/0625's title ends 24pt past the margin): it would wrap, the folio alone under the title.
func (f furnPlace) fitted(line furnLine, expr string) string {
	if len(line.segments) == 0 || line.width() <= f.right-f.left+furnEdgeSlack {
		return expr
	}
	return "layout(room => { let line = " + expr + "; set text(size: 1em * calc.min(1, room.width / measure(line).width)); line })"
}

// width is the line's recorded width, or what its parts may take together with the longest names of headings in them.
func (line furnLine) width() float64 {
	recorded, taken, grown := line.segments[len(line.segments)-1].x1-line.segments[0].x0, 0.0, false
	for _, segment := range line.segments {
		taken += max(segment.x1-segment.x0, segment.grown)
		grown = grown || segment.grown > 0
	}
	if !grown {
		return recorded
	}
	return max(recorded, taken+float64(float64(len(line.segments)-1)*furnSegmentGapPt))
}

// furnSized is the line expression, wrapped in its recorded size when it differs from
// the body size.
func furnSized(line furnLine, body float64, offset int) string {
	return furnStyled(line, body, furnLineExpr(line, offset))
}

// furnStyled is the line's expression expr in its recorded size, family and weight.
func furnStyled(line furnLine, body float64, expr string) string {
	args := []string{}
	if line.size > 0 && body > 0 && absFloat(line.size-body) > 0.5 {
		args = append(args, "size: "+text.FormatPoints(line.size))
	}
	if family := furnFont(line.style); family != "" {
		args = append(args, "font: "+text.TypstString(family))
	}
	if weight := stylemodel.Weights[line.style.series]; weight != 0 && weight != 400 {
		args = append(args, "weight: "+strconv.Itoa(weight))
	}
	if len(args) == 0 {
		return expr
	}
	return "text(" + strings.Join(args, ", ") + ")[#" + expr + "]"
}

// furnFont is the Typst font name a recorded style maps to: only the bundled faces the
// Typst writer already uses (typstinline's generic mapping: a monospace run is #raw,
// whose face is DejaVu Sans Mono; serif, sans-serif and unknown inherit Typst's default
// body/heading face). Typst compiles with --ignore-system-fonts, so any other family,
// including the "unknown" sentinel and a raw NFSS name, is inherited, never emitted.
func furnFont(style furnStyle) string {
	if style.family == "monospace" {
		return "DejaVu Sans Mono"
	}
	return ""
}
