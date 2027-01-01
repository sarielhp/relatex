package html

import (
	"slices"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Column-width rules of a ruled float or algorithm: the TeX rule span stays hidden at its printed
// size (for the browser check), while a border on the block draws the full-width rule on its own line.

const (
	maxAcrossRuleHeight = 6 * 65536 // 6 pt: thicker rules are area fills, not dividing rules
	minAcrossRuleTol    = 4 * 65536 // 4 pt minimum tolerance when matching column width
)

const acrossRuleCSS = `[data-across-rule] { position: relative; }
[data-across-rule] [data-frame-hidden] { position: absolute !important; top: 0; left: 0; }
p[data-across-rule="only"], span[data-across-rule="only"] { height: 0; line-height: 0; overflow: hidden; margin: .35rem 0; }
p[data-across-rule="only"] { margin-top: 1rem; }
[data-across-rule="top"], [data-across-rule="both"] { padding-top: .35rem; }
[data-across-rule="bottom"], [data-across-rule="both"] { padding-bottom: .35rem; }
[data-across-rule="only"] + [data-structure="float_caption"] > p:first-child { margin-top: .35rem; }
[data-structure="float_caption"] > p[data-across-rule="bottom"]:last-child { margin-bottom: .45rem; }
p[data-across-rule="only"] + p, p[data-across-rule="only"] + .program, p[data-across-rule="bottom"] + .program, p[data-across-rule="both"] + .program, [data-ruled] > [data-structure="float_caption"] + p { margin-top: .45rem; }
[data-across-rule="bottom"] > [data-program-bar], [data-across-rule="both"] > [data-program-bar] { bottom: .35rem; }
[data-ruled] p { overflow-wrap: break-word; }
[data-ruled] [data-wide], .program [data-wide], [data-ruled] .display_math, [data-ruled] .table-scroll { max-width: 100%; }
`

type acrossEdges struct {
	only        bool
	top, bottom *paperdoc.Span
	hidden      []*paperdoc.Span
}

func (e acrossEdges) any() bool { return len(e.hidden) > 0 }

func (p *Paper) columnWidths() []int64 {
	if p.inFloat && p.floatWidth > 0 {
		return []int64{p.floatWidth}
	}
	if p.doc == nil || p.doc.PageGeometry == nil {
		return nil
	}
	g := p.doc.PageGeometry
	widths := slices.Clone(p.boxRules())
	add := func(w int64) {
		if w > 0 && !slices.Contains(widths, w) {
			widths = append(widths, w)
		}
	}
	tw, sep := derefInt64(g.TextWidthSP), derefInt64(g.ColumnSepSP)
	add(derefInt64(g.ColumnWidthSP))
	add(tw)
	if g.TwoColumn != nil && *g.TwoColumn && tw > sep {
		add((tw - sep) / 2)
	}
	for _, d := range g.Deltas {
		if w := derefInt64(d.TextWidthSP); w > 0 {
			tw = w
			add(tw)
		}
		if d.TwoColumn != nil && *d.TwoColumn && tw > sep {
			add((tw - sep) / 2)
		}
	}
	return widths
}

func derefInt64(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func isColumnRule(span *paperdoc.Span, widths []int64) bool {
	if len(widths) == 0 || !paperdoc.AcrossRule(span) || span.Extra["frame_hidden"] == true ||
		*span.HeightSP+*span.DepthSP > maxAcrossRuleHeight ||
		span.MarginLeftSP != nil || span.MarginRightSP != nil ||
		span.Extra["margin_left_sp"] != nil || span.Extra["margin_right_sp"] != nil {
		return false
	}
	return slices.ContainsFunc(widths, func(col int64) bool {
		diff := *span.WidthSP - col
		return col > 0 && max(diff, -diff) <= max(col/12, minAcrossRuleTol)
	})
}

// acrossRules are the rules over and under the words of a paragraph. Outside a float, a rule that is a paragraph of its own keeps its size;
// one as wide as the column behind words stood on a line of its own in print (JFM's rule under the key words, papers6/0538).
func (p *Paper) acrossRules(content []*paperdoc.Span) acrossEdges {
	edges := extractAcrossRules(content, p.columnWidths())
	if edges.only && !p.inFloat {
		return extractAcrossRules(content, p.boxRules())
	}
	return edges
}

func ignorableEdgeSpan(span *paperdoc.Span) bool {
	return span == nil || paperdoc.BlankSpan(span) || (span.Type == "rule" && span.Extra["frame_hidden"] == true)
}

func extractAcrossRules(content []*paperdoc.Span, widths []int64) acrossEdges {
	if len(widths) == 0 {
		return acrossEdges{}
	}
	var edges acrossEdges
	first := 0
	for ; first < len(content); first++ {
		if ignorableEdgeSpan(content[first]) {
			continue
		}
		if !isColumnRule(content[first], widths) {
			break
		}
		if edges.top == nil {
			edges.top = content[first]
		}
		edges.hidden = append(edges.hidden, content[first])
	}
	if first == len(content) {
		edges.only = edges.top != nil
		return edges
	}
	for last := len(content) - 1; last >= first; last-- {
		if ignorableEdgeSpan(content[last]) {
			continue
		}
		if !isColumnRule(content[last], widths) {
			break
		}
		if edges.bottom == nil {
			edges.bottom = content[last]
		}
		edges.hidden = append(edges.hidden, content[last])
	}
	return edges
}

func acrossRuleAttrs(edges acrossEdges) (attr, css string) {
	switch {
	case edges.only:
		return ` data-across-rule="only"`, borderCSSDecl("top", edges.top)
	case edges.top != nil && edges.bottom != nil:
		return ` data-across-rule="both"`, borderCSSDecl("top", edges.top) + ";" + borderCSSDecl("bottom", edges.bottom)
	case edges.top != nil:
		return ` data-across-rule="top"`, borderCSSDecl("top", edges.top)
	case edges.bottom != nil:
		return ` data-across-rule="bottom"`, borderCSSDecl("bottom", edges.bottom)
	default:
		return "", ""
	}
}

func borderCSSDecl(side string, span *paperdoc.Span) string {
	color := "currentColor"
	if span.Color != nil {
		color = *span.Color
	}
	return "border-" + side + ":" + htmlkit.Pixels(*span.HeightSP+*span.DepthSP) + "px solid " + color
}

func hasTableGrid(spans []*paperdoc.Span) bool {
	return slices.ContainsFunc(spans, func(span *paperdoc.Span) bool { return span != nil && span.Type == "table_grid" })
}
