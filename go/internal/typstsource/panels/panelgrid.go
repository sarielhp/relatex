package panels

import (
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"math"
	"slices"
	"strings"
)

// MiniPanelBlocks is the floatBody hook for minipage panels: the rendered
// blocks for the panel run at parts[index] and how many parts it consumes.
// A run reaching an interior float_caption is parsed segment by segment
// (papers/1174's two minipage columns, papers/0097's stacked captioned
// pairs): segments stand side by side when each is a column of the same
// float and the columns together fit the float's width, stacked otherwise;
// a non-final segment's caption prints as text under it instead of running
// into the subcaptions. Without an interior caption a run is claimed when
// it holds two or more panels, or one panel with several subcaptions --
// the forms T13's panelRows left stacked or run together.
func MiniPanelBlocks(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string) ([]string, int, bool) {
	group, end, ok := miniParseGroup(ctx, env, facts, parts, index, skipID)
	if !ok {
		return nil, 0, false
	}
	if end < len(parts) && parts[end].Type == "float_caption" && parts[end].ID != skipID {
		return miniCaptionedRun(ctx, env, facts, parts, index, skipID, group)
	}
	if group.panels >= 2 || miniGroupMultiSubcap(group) {
		return miniGroupBlocks(ctx, env, facts, group), group.consumed, true
	}
	return nil, 0, false
}

func miniGroupMultiSubcap(group *miniGroup) bool {
	for _, row := range group.rows {
		for _, panel := range row {
			if len(panel.subcapParas) >= 2 {
				return true
			}
		}
	}
	return false
}

func miniGroupHasSubcap(group *miniGroup) bool {
	for _, row := range group.rows {
		for _, panel := range row {
			if panel.hasSubcap() {
				return true
			}
		}
	}
	return false
}

// miniGroupWidth is a group's widest row at the recorded widths.
func miniGroupWidth(group *miniGroup) float64 {
	width := 0.0
	for _, row := range group.rows {
		rowWidth := panelGutterPt * float64(max(len(row)-1, 0))
		for _, panel := range row {
			rowWidth += panel.width
		}
		width = max(width, rowWidth)
	}
	return width
}

// miniSegmentsSideBySide: columns of one float stand side by side when each
// segment is at most a column of the float's width and together they fit
// that width (scaled to the Typst text width where the float was wider),
// or fit the Typst text width outright. A segment as wide as the float
// (papers/0097's stacked captioned pairs) stacks.
func miniSegmentsSideBySide(ctx *core.Ctx, env core.Env, facts *Facts, segments []*miniSegment) bool {
	ref := miniRefWidth(ctx, env, facts, segmentFirstNode(segments[0].group))
	total := panelGutterPt * float64(len(segments)-1)
	allSubcap := true
	for _, segment := range segments {
		width := miniGroupWidth(segment.group)
		if width > 0.7*ref {
			return false
		}
		total += width
		if !miniGroupHasSubcap(segment.group) {
			allSubcap = false
		}
	}
	return total <= ctx.MiniContainerWidth(env) || (allSubcap && total <= 1.25*ref)
}

// segmentFirstNode is a group's first panel's paragraph, the node its float is read from.
func segmentFirstNode(group *miniGroup) *paperdoc.Node {
	for _, row := range group.rows {
		if len(row) > 0 {
			return row[0].node
		}
	}
	return nil
}

// miniCaptionText is an interior caption printed whole (head included), its
// labels placed where it stands.
func miniCaptionText(ctx *core.Ctx, env core.Env, caption *paperdoc.Node) string {
	parts := []string{}
	if anchors := ctx.AnchorPlacer().Anchors(caption.ID); anchors != "" {
		parts = append(parts, anchors)
	}
	for _, id := range caption.Children {
		if text := strtext.Strip(ctx.Renderer().Paragraph(ctx, ctx.Node(id), env)); text != "" {
			parts = append(parts, text)
		}
	}
	return markup.JoinPresent(" ", parts...)
}

// fitWidths scales widths proportionally to available when their row with
// gutters exceeds it; narrower rows keep the recorded widths.
func fitWidths(widths []float64, available float64) []float64 {
	out := make([]float64, len(widths))
	copy(out, widths)
	if len(widths) == 0 {
		return out
	}
	sum := 0.0
	for _, width := range widths {
		sum += width
	}
	gutters := float64(panelGutterPt * float64(len(widths)-1))
	if sum <= 0 || sum+gutters <= available {
		return out
	}
	scale := (available - gutters) / sum
	for index, width := range widths {
		out[index] = floorHundredth(width * scale)
	}
	return out
}

// floorHundredth is width rounded down to the hundredth of a point the writer prints: a fitted row rounded
// to nearest could print a few hundredths wider than its container (two 229.925pt columns as 229.93pt).
func floorHundredth(width float64) float64 {
	return math.Floor(float64(width*100)+floatSlack) / 100
}

func scaledImageSpan(span *paperdoc.Span, widthPt float64) *paperdoc.Span {
	if span == nil || widthPt <= 0 {
		return span
	}
	copied := *span
	width := geometry.BPToSP(widthPt)
	copied.WidthSP = &width
	return &copied
}

// scaledSpans is spans with the panel image set at the column width.
func scaledSpans(spans []*paperdoc.Span, image *paperdoc.Span, widthPt float64) []*paperdoc.Span {
	out := make([]*paperdoc.Span, len(spans))
	copy(out, spans)
	for index, span := range spans {
		if span == image {
			out[index] = scaledImageSpan(span, widthPt)
			break
		}
	}
	return out
}

func miniGroupBlocks(ctx *core.Ctx, env core.Env, facts *Facts, group *miniGroup) []string {
	blocks := []string{}
	for _, row := range group.rows {
		if len(row) == 0 {
			continue
		}
		widths := make([]float64, len(row))
		images := make([]*paperdoc.Span, len(row))
		for index, panel := range row {
			widths[index], images[index] = panel.width, panel.image
		}
		// A model row wider than the recorded reference was several LaTeX rows
		// (stacked or wrapped panels in one paragraph): split it at the
		// recorded widths rather than scaling every panel down (figures.go).
		ref := recordedRefWidth(ctx, facts, ctx.MiniContainerWidth(env), row[0].node)
		if slices.ContainsFunc(row, func(panel *miniPanel) bool { return panel.beside }) {
			ref = 0 // a row as LaTeX printed it
		}
		for _, chunk := range panelChunks(ctx, facts, row[0].node, images, widths, ref) {
			subRow := make([]*miniPanel, len(chunk))
			subWidths := make([]float64, len(chunk))
			for index, panelIndex := range chunk {
				subRow[index] = row[panelIndex]
				subWidths[index] = widths[panelIndex]
			}
			blocks = append(blocks, miniPanelRowGrid(ctx, env, subRow, fitWidths(subWidths, ctx.MiniContainerWidth(env))))
		}
	}
	return blocks
}

// miniGroupBlocksScaled is a segment's rows at a further scale (its column
// in a side-by-side segment grid is narrower than the text width). Inner
// gutters stay at panelGutterPt while panel widths scale, so each row is
// fitted with its gutters into the segment column.
func miniGroupBlocksScaled(ctx *core.Ctx, env core.Env, group *miniGroup, scale, columnWidth float64) []string {
	blocks := []string{}
	for _, row := range group.rows {
		if len(row) == 0 {
			continue
		}
		widths := make([]float64, len(row))
		for index, panel := range row {
			widths[index] = strtext.RubyRound(panel.width * scale)
		}
		blocks = append(blocks, miniPanelRowGrid(ctx, env, row, fitWidths(widths, columnWidth)))
	}
	return blocks
}

// miniSegmentGrid is the side-by-side columns of a multi-caption float: one
// grid at the segments' widths scaled to the text width, each column its
// panels over its subcaptions over its interior caption. The float's own
// caption (the last segment's) prints below the grid.
func miniSegmentGrid(ctx *core.Ctx, env core.Env, segments []*miniSegment) string {
	widths := make([]float64, len(segments))
	for index, segment := range segments {
		widths[index] = miniGroupWidth(segment.group)
	}
	columns := fitWidths(widths, ctx.MiniContainerWidth(env))
	cells := make([]string, len(segments))
	for index, segment := range segments {
		scale := 1.0
		if widths[index] > 0 {
			scale = columns[index] / widths[index]
		}
		parts := miniGroupBlocksScaled(ctx, env, segment.group, scale, columns[index])
		if segment.caption != nil {
			if text := miniCaptionText(ctx, env, segment.caption); text != "" {
				parts = append(parts, text)
			}
		}
		cells[index] = "[" + markup.JoinPresent("\n", parts...) + "]"
	}
	columnArgs := make([]string, len(columns))
	for index, width := range columns {
		columnArgs[index] = strtext.FormatPoints(width)
	}
	return "#grid(columns: (" + strings.Join(columnArgs, ", ") + ",), column-gutter: " +
		strtext.FormatPoints(panelGutterPt) + ", " + strings.Join(cells, ", ") + ")"
}

// miniPanelRowGrid is one panel row: a grid at the given column widths,
// each panel its image over its subcaption, centred as LaTeX centres it.
func miniPanelRowGrid(ctx *core.Ctx, env core.Env, row []*miniPanel, colWidths []float64) string {
	columns := make([]string, len(row))
	cells := make([]string, len(row))
	for index, panel := range row {
		columns[index] = strtext.FormatPoints(colWidths[index])
		cells[index] = "[" + miniPanelCell(ctx, env, panel, colWidths[index]) + "]"
	}
	return "#grid(columns: (" + strings.Join(columns, ", ") + ",), column-gutter: " +
		strtext.FormatPoints(panelGutterPt) + ", " + strings.Join(cells, ", ") + ")"
}

func miniPanelCell(ctx *core.Ctx, env core.Env, panel *miniPanel, colWidth float64) string {
	return "#align(center)[" + miniPanelBody(ctx, env, panel, colWidth) + "]"
}

func miniPanelBody(ctx *core.Ctx, env core.Env, panel *miniPanel, colWidth float64) string {
	parts := []string{}
	if panel.inlineSpans != nil {
		parts = append(parts, miniInlinePanelParts(ctx, env, panel, colWidth)...)
		if panel.captioned() && legendStart(panel.inlineSpans) < len(panel.inlineSpans) {
			parts[len(parts)-1] += ` \`
		}
	} else {
		image := ctx.Renderer().Image(ctx, scaledImageSpan(panel.image, colWidth))
		parts = append(parts, markup.JoinPresent(" ", ctx.AnchorPlacer().Anchors(panel.node.ID), image))
	}
	if len(panel.subcapParas) == 1 {
		parts = append(parts, strtext.Strip(ctx.Renderer().Paragraph(ctx, panel.subcapParas[0], env)))
	} else if len(panel.subcapParas) > 1 {
		// Several subcaptions under one panel stand side by side under it
		// (papers/1174's "(a) Intel" "(b) AMD" under the minipage image).
		cells := make([]string, len(panel.subcapParas))
		for index, para := range panel.subcapParas {
			cells[index] = "[" + strtext.Strip(ctx.Renderer().Paragraph(ctx, para, env)) + "]"
		}
		parts = append(parts, "#grid(columns: ("+strings.Repeat("1fr, ", len(cells))+
			"), column-gutter: "+strtext.FormatPoints(panelGutterPt)+", "+strings.Join(cells, ", ")+")")
	}
	if panel.subcapSpans != nil {
		body := strtext.Strip(ctx.Renderer().Inline(ctx, panel.subcapSpans, panel.subcapOwner.ID, 0, env))
		if panel.subcapAnchors {
			body = markup.JoinPresent(" ", ctx.AnchorPlacer().Anchors(panel.subcapOwner.ID), body)
		}
		parts = append(parts, body)
	}
	return markup.JoinPresent("\n", parts...)
}

// miniInlinePanelParts renders a row-paragraph panel: its image, its inline
// subcaption on a line under it when it has one, or all spans inline together.
func miniInlinePanelParts(ctx *core.Ctx, env core.Env, panel *miniPanel, colWidth float64) []string {
	if subcap := inlineSubcapSpans(panel.inlineSpans, panel.image); subcap != nil {
		image := ctx.Renderer().Image(ctx, scaledImageSpan(panel.image, colWidth))
		if panel.anchors {
			image = markup.JoinPresent(" ", ctx.AnchorPlacer().Anchors(panel.node.ID), image)
		}
		parts := []string{strtext.Strip(image)}
		if text := strtext.Strip(ctx.Renderer().Inline(ctx, subcap, panel.node.ID, 0, env)); text != "" {
			parts = append(parts, text)
		}
		return parts
	}
	body := strtext.Strip(ctx.Renderer().Inline(ctx, scaledSpans(panel.inlineSpans, panel.image, colWidth), panel.node.ID, 0, env))
	if panel.anchors {
		body = markup.JoinPresent(" ", ctx.AnchorPlacer().Anchors(panel.node.ID), body)
	}
	return []string{body}
}

// inlineSubcapSpans returns the spans after panel image when they hold a visible
// text subcaption, so the body sets it on a line under the image instead of
// inline beside it.
func inlineSubcapSpans(spans []*paperdoc.Span, image *paperdoc.Span) []*paperdoc.Span {
	if image == nil {
		return nil
	}
	at := -1
	for index, span := range spans {
		if span == image {
			at = index
			break
		}
	}
	if at < 0 || at+1 >= len(spans) {
		return nil
	}
	for _, span := range spans[at+1:] {
		if span.Type == "text" && strtext.Strip(strtext.PtrText(span.Text)) != "" {
			return spans[at+1:]
		}
		if span.Type != "text" && span.Type != "image" {
			return spans[at+1:]
		}
	}
	return nil
}

// floatSlack absorbs binary floating-point error in floorHundredth (229.93 is 22992.999999999996 hundredths),
// far below the hundredth of a point it rounds to.
const floatSlack = 1e-9
