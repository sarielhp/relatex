package panels

import (
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// panelRowChunks splits one model panel row into Typst rows at the recorded
// widths, instead of squeezing every panel of the row into a single Typst row.
//
// A paragraph holding several images is not always one LaTeX row: stacked
// subfigures (papers6/0741's five \linewidth panels, papers/0164's three
// height=7cm panels) and wrapped rows (papers6/1281's six 0.3\textwidth
// subfloats, three to a LaTeX line) land in the model as one paragraph, and
// fitWidths then scaled each panel to a fraction of its printed width
// (486pt panels at 92.72pt, ratio 0.19) to force the row into the Typst text
// width. LaTeX set those panels in rows of the recorded width, so the Typst
// rows are those rows: panels pack greedily while the row fits the recorded
// reference width.
//
// A Typst row holds panels while their recorded widths sum to at most the
// reference plus a tiny rounding slack, the rule LaTeX broke the paragraph by:
// the glue between panels (\hfill, a space) is no part of the recorded widths
// and stretches or shrinks to fill the line, so the grid's own gutter
// (panelGutterPt) does not decide a break. Counting it split papers/0226's
// 230.4pt panels one to a row in a 465.85pt text block (466.8pt with the
// gutter, 460.8pt as LaTeX set two of them). The callers fit each row with its
// gutters to the container (fitWidths), so no emitted row is wider than the
// container.
func panelRowChunks(widths []float64, ref float64) [][]int {
	all := make([]int, len(widths))
	for index := range widths {
		all[index] = index
	}
	if len(widths) < 2 || ref <= 0 {
		return [][]int{all}
	}
	chunks := [][]int{}
	current := []int{}
	currentWidth := 0.0
	for index, width := range widths {
		// Same rounding slack as packMiniLone: widths and ref are rounded to the
		// hundredth of a point, so allow half a hundredth per rounded operand.
		slack := float64(0.005*float64(len(current)+2)) + floatSlack
		if len(current) > 0 && currentWidth+width > ref+slack {
			chunks = append(chunks, current)
			current, currentWidth = nil, 0
		}
		current = append(current, index)
		currentWidth += width
	}
	if len(current) > 0 {
		chunks = append(chunks, current)
	}
	return chunks
}

// floatRecordedWidthPt returns the float's recorded TeX width in bp, or 0 when absent.
func floatRecordedWidthPt(node *paperdoc.Node) float64 {
	if node == nil || node.Semantics == nil || node.Semantics.WidthSP == nil || *node.Semantics.WidthSP <= 0 {
		return 0
	}
	return strtext.RubyRound(geometry.SPToBP(float64(*node.Semantics.WidthSP)))
}

// recordedRefWidth is the width a panel row packs against: its recorded container width
// when available (plus a wider image in a column-spanning float), else its derived container.
func recordedRefWidth(ctx *core.Ctx, facts *Facts, container float64, first *paperdoc.Node) float64 {
	if first == nil || facts.CellWidthPt > 0 {
		return container
	}
	float := enclosingFloat(ctx, facts, first.ID)
	if w := floatRecordedWidthPt(float); w > 0 {
		if floatSpansColumns(ctx, facts, float) {
			return max(w, floatImageWidth(ctx, float))
		}
		return w
	}
	if columnFloat(ctx, facts, first.ID) {
		return container
	}
	if floatSpansColumns(ctx, facts, float) {
		return max(container, floatImageWidth(ctx, float))
	}
	return container
}

// maxFloatNesting bounds the walk from a panel paragraph up to its float (a subfigure or a minipage
// nests a few levels; floatImageStats walks the same depth down).
const maxFloatNesting = 8

// enclosingFloat walks up from a node to its figure or table float.
func enclosingFloat(ctx *core.Ctx, facts *Facts, id string) *paperdoc.Node {
	if facts.ParentID == nil {
		return nil
	}
	for range maxFloatNesting {
		parentID, ok := facts.ParentID(id)
		if !ok {
			return nil
		}
		parent := ctx.Doc.Nodes[parentID]
		if parent == nil {
			return nil
		}
		if parent.Type == "figure_float" || parent.Type == "table_float" {
			return parent
		}
		id = parentID
	}
	return nil
}

// columnFloat reports whether the node's float is a column float by its printed caption, on a
// two-column page.
func columnFloat(ctx *core.Ctx, facts *Facts, id string) bool {
	if facts.Page.Columns <= 1 {
		return false
	}
	float := enclosingFloat(ctx, facts, id)
	if float == nil {
		return false
	}
	return facts.Page.ColumnByCaption(ctx.Doc.Nodes, float)
}

// floatSpansColumns reports whether float is set across the full text width: every float on a
// one-column page does, and on a two-column page only a wide float (WideFloatOptions).
func floatSpansColumns(ctx *core.Ctx, facts *Facts, float *paperdoc.Node) bool {
	if float == nil {
		return false
	}
	if facts.Page.Columns <= 1 {
		return true
	}
	return strings.Contains(ctx.Floats.WideFloatOptions(float), "parent")
}

// floatImageWidth is the widest recorded image width inside float, walking its descendants like
// floatImageStats does.
func floatImageWidth(ctx *core.Ctx, float *paperdoc.Node) float64 {
	if float == nil {
		return 0
	}
	widest := 0.0
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		if depth > maxFloatNesting {
			return
		}
		node := ctx.Doc.Nodes[id]
		if node == nil {
			return
		}
		for _, span := range node.Content {
			if span != nil && span.Type == "image" && span.WidthSP != nil {
				widest = max(widest, strtext.RubyRound(geometry.SPToBP(float64(*span.WidthSP))))
			}
		}
		for _, child := range node.Children {
			walk(child, depth+1)
		}
	}
	walk(float.ID, 0)
	return widest
}
