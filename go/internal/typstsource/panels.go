package typstsource

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Minipage/subfigure panels (papers/1174 Figs. 3-4, papers5/1553's minipage
// figures, papers6/0360 Fig. 1): the model records a minipage row as flat
// paragraphs -- a paragraph holding the row's images, a paragraph holding
// their subcaptions, lone image paragraphs each followed by their subcaption,
// or two caption-bearing columns in one float -- where T13's panelRows only
// saw a row of images in one paragraph and lone image + subcaption pairs.
// This file parses those recorded forms and sets each panel's subcaption
// under its image in a grid at the recorded widths (scaled as a row to the
// Typst text width when the LaTeX float was wider), the float's caption
// staying below the grid through float's own caption argument.

// miniPanel is one panel of a minipage/subfigure group as parsed here.
type miniPanel struct {
	node          *paperdoc.Node   // the paragraph holding the image
	image         *paperdoc.Span   // the panel's image span
	inlineSpans   []*paperdoc.Span // a row paragraph panel: image and inline subcaption spans; nil for a lone image
	subcapParas   []*paperdoc.Node // whole subcaption paragraphs after a lone image
	subcapSpans   []*paperdoc.Span // this panel's segment of a split subcaption paragraph
	subcapOwner   *paperdoc.Node   // the paragraph subcapSpans came from
	subcapAnchors bool             // place subcapOwner's labels before this segment
	width         float64          // the image's fitted width, in points
	anchors       bool             // carries its row paragraph's labels (its first panel)
}

func (p *miniPanel) hasSubcap() bool {
	if len(p.subcapParas) > 0 || p.subcapSpans != nil {
		return true
	}
	for _, span := range p.inlineSpans {
		if span != p.image && span.Type == "text" && strip(ptrText(span.Text)) != "" {
			return true
		}
	}
	return false
}

// miniSegment is one caption-terminated segment of a multi-caption float:
// a minipage column (papers/1174) or one captioned row of a stacked pair
// (papers/0097). caption is nil for the last segment, whose caption is the
// float's own (skipID) and prints below the grid.
type miniSegment struct {
	group   *miniGroup
	caption *paperdoc.Node
}

// miniGroup is a parsed run of panels: rows of panels ready to grid.
type miniGroup struct {
	rows     [][]*miniPanel
	panels   int
	consumed int
}

// subcapMarker is a subcaption label "(a)", "(1)", "(iv)" as the model
// records it at the start of a subcaption span or paragraph.
var subcapMarker = regexp.MustCompile(`\(\w+\)`)

// miniSubcapPara reports a paragraph that is a subcaption: short-marked text
// (its plain text opens with "(a)"-style label), holding no image, wherever
// it stands in the float. T13's captionParagraph also bounded the length;
// a minipage subcaption row can run long (papers5/1553 Fig. 2's "(a) Initial
// grid ... (b) The next set ..."), so the marker, not the length, decides.
func (e *exporter) miniSubcapPara(node *paperdoc.Node) bool {
	if node.Type != "paragraph" || len(e.bibliography[node.ID]) > 0 || e.headSkips[node.ID] > 0 {
		return false
	}
	if _, heading := e.headingInfo[node.ID]; heading || e.algorithmParagraph(node) {
		return false
	}
	for _, span := range node.Content {
		switch span.Type {
		case "text", "math", "reference":
		default:
			return false
		}
	}
	text := strip(plain(node))
	return strings.HasPrefix(text, "(") && sequenceSubcapMarker(text[:min(len(text), 12)])
}

// sequenceSubcapMarker reports text opening with a label of a sequence:
// one letter, a number or a roman numeral in parentheses. A parenthetical
// such as "(blue) points" is caption text, no label.
func sequenceSubcapMarker(text string) bool {
	loc := subcapMarker.FindStringIndex(text)
	if loc == nil || loc[0] != 0 {
		return false
	}
	inner := text[1 : loc[1]-1]
	if len(inner) == 1 || isAllDigits(inner) {
		return true
	}
	return slices.Contains(romanLabels, inner)
}

// splitSpansByMarker splits spans into segments at the subcaption markers
// in text spans; labels[i] is segment i's marker ("" before the first). A
// marker opens a segment only when it is the next label in sequence after
// the first: caption text holds its own parentheticals ("(blue)", "(black)"
// in papers5/1553 Fig. 2's (c) subcaption) and those are no labels.
func splitSpansByMarker(spans []*paperdoc.Span) ([][]*paperdoc.Span, []string) {
	segments := [][]*paperdoc.Span{}
	labels := []string{}
	current := []*paperdoc.Span{}
	label := ""
	expect := ""
	for _, span := range spans {
		if span.Type != "text" {
			current = append(current, span)
			continue
		}
		text := ptrText(span.Text)
		for {
			loc := acceptedMarker(text, expect, current)
			if loc == nil {
				if text != "" {
					current = append(current, withText(span, text))
				}
				break
			}
			if loc[0] > 0 {
				current = append(current, withText(span, text[:loc[0]]))
			}
			segments = append(segments, current)
			labels = append(labels, label)
			label = text[loc[0]:loc[1]]
			expect = nextSubcapLabel(label)
			current = []*paperdoc.Span{withText(span, label)}
			text = text[loc[1]:]
			if text == "" {
				break
			}
		}
	}
	segments = append(segments, current)
	labels = append(labels, label)
	return segments, labels
}

// acceptedMarker is the next subcaption marker in text, or nil: the first
// marker where no real text precedes it, afterwards only the marker whose
// label is expect ("(b)" after "(a)").
func acceptedMarker(text string, expect string, current []*paperdoc.Span) []int {
	for offset := 0; offset < len(text); {
		loc := subcapMarker.FindStringIndex(text[offset:])
		if loc == nil {
			return nil
		}
		start, end := offset+loc[0], offset+loc[1]
		found := text[start:end]
		if expect == "" {
			if strip(text[:start]) == "" && strip(spansPlainText(current)) == "" {
				return []int{start, end}
			}
		} else if found == expect {
			return []int{start, end}
		}
		offset = end
	}
	return nil
}

var romanLabels = []string{"i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix", "x", "xi", "xii", "xiii", "xiv", "xv"}

// nextSubcapLabel is the label after "(a)"-style marker: the next letter,
// number or roman numeral; "" when the form is unknown (no further split).
func nextSubcapLabel(marker string) string {
	inner := strings.TrimSuffix(strings.TrimPrefix(marker, "("), ")")
	switch {
	case len(inner) == 1 && inner[0] >= 'a' && inner[0] < 'z':
		return "(" + string(inner[0]+1) + ")"
	case len(inner) == 1 && inner[0] >= 'A' && inner[0] < 'Z':
		return "(" + string(inner[0]+1) + ")"
	case inner != "" && inner == strings.TrimSpace(inner) && isAllDigits(inner):
		number, err := strconv.Atoi(inner)
		if err != nil {
			return ""
		}
		return "(" + strconv.Itoa(number+1) + ")"
	default:
		for index, label := range romanLabels {
			if inner == label && index+1 < len(romanLabels) {
				return "(" + romanLabels[index+1] + ")"
			}
		}
	}
	return ""
}

func isAllDigits(text string) bool {
	for _, char := range text {
		if char < '0' || char > '9' {
			return false
		}
	}
	return text != ""
}

func spansPlainText(spans []*paperdoc.Span) string {
	var builder strings.Builder
	for _, span := range spans {
		if span.Type == "text" {
			builder.WriteString(ptrText(span.Text))
		}
	}
	return builder.String()
}

// usableSegments drops a leading segment holding only whitespace before the
// first marker (the space before "(a)" in " (a) Intel").
func usableSegments(segments [][]*paperdoc.Span, labels []string) ([][]*paperdoc.Span, []string) {
	for len(segments) > 1 && labels[0] == "" && strip(spansPlainText(segments[0])) == "" {
		segments, labels = segments[1:], labels[1:]
	}
	return segments, labels
}

// miniLonePanel is a lone image paragraph at parts[index] with the
// subcaption paragraphs after it: every following marker paragraph (one per
// panel in a subfigure row, several under one wide image in papers/1174),
// or T13's single short caption paragraph where no marker opens it.
func (e *exporter) miniLonePanel(parts []*paperdoc.Node, index int, skipID string) (*miniPanel, int, bool) {
	node := parts[index]
	images, eligible := e.panelParagraph(node)
	if !eligible || len(images) != 1 {
		return nil, 0, false
	}
	panel := &miniPanel{node: node, image: images[0], width: e.imageWidthPt(images[0])}
	consumed := 1
	for next := index + 1; next < len(parts); next++ {
		part := parts[next]
		if part.ID == skipID || part.Type == "float_caption" || !e.miniSubcapPara(part) {
			break
		}
		panel.subcapParas = append(panel.subcapParas, part)
		consumed++
	}
	if len(panel.subcapParas) == 0 {
		if caption := e.panelCaption(parts, index, skipID); caption != nil {
			panel.subcapParas = append(panel.subcapParas, caption)
			consumed = 2
		}
	}
	return panel, consumed, true
}

// miniRowPanelGroup is a row paragraph at parts[index] (two or more images)
// with its subcaptions: inline after each image, redistributed from a
// trailing "(a) (b)" where the model set the subcaption row after the last
// image (papers5/1553's minipage rows), or split from the marker paragraph
// after the row (the same paper's Fig. 2 and Fig. 10).
func (e *exporter) miniRowPanelGroup(parts []*paperdoc.Node, index int, skipID string) ([]*miniPanel, int, bool) {
	node := parts[index]
	images, eligible := e.panelParagraph(node)
	if !eligible || len(images) < 2 {
		return nil, 0, false
	}
	panels := e.miniRowPanels(node)
	if len(panels) == 0 {
		return nil, 0, false
	}
	e.miniRedistributeTail(panels)
	if index+1 < len(parts) {
		next := parts[index+1]
		if next.ID != skipID && next.Type != "float_caption" && e.miniSubcapPara(next) {
			miniAssignSubcaps(panels, next)
			return panels, 2, true
		}
	}
	return panels, 1, true
}

// miniRowPanels is the panels of a row paragraph, one per image.
func (e *exporter) miniRowPanels(node *paperdoc.Node) []*miniPanel {
	panels := []*miniPanel{}
	for _, fp := range e.rowPanels(node) {
		panel := &miniPanel{node: node, inlineSpans: fp.spans, width: fp.width, anchors: fp.anchors}
		for _, span := range fp.spans {
			if span.Type == "image" {
				panel.image = span
				break
			}
		}
		panels = append(panels, panel)
	}
	return panels
}

// miniAssignSubcaps splits a marker paragraph after a row into segments and
// gives segment i to panel i (surplus segments join the last panel).
func miniAssignSubcaps(panels []*miniPanel, next *paperdoc.Node) {
	segments, _ := usableSegments(splitSpansByMarker(next.Content))
	for offset, segment := range segments {
		target := panels[len(panels)-1]
		if offset < len(panels) {
			target = panels[offset]
		}
		if target.subcapSpans != nil {
			target.subcapSpans = append(target.subcapSpans, segment...)
			continue
		}
		target.subcapSpans = segment
		target.subcapOwner = next
		target.subcapAnchors = offset == 0
	}
}

// miniRedistributeTail moves a trailing subcaption row ("(a) (b)" set after
// the row's last image, where the minipage subcaptions land in the model)
// onto the panels it names, when the earlier panels carry no inline caption.
func (e *exporter) miniRedistributeTail(panels []*miniPanel) {
	last := panels[len(panels)-1]
	at := -1
	for index, span := range last.inlineSpans {
		if span == last.image {
			at = index
			break
		}
	}
	if at < 0 || at+1 >= len(last.inlineSpans) {
		return
	}
	segments, labels := usableSegments(splitSpansByMarker(last.inlineSpans[at+1:]))
	if len(segments) < 2 || labels[0] == "" {
		return
	}
	for _, panel := range panels[:len(panels)-1] {
		for _, span := range panel.inlineSpans {
			if span.Type == "text" && strip(ptrText(span.Text)) != "" {
				return
			}
		}
	}
	for index, panel := range panels {
		if index < len(segments) {
			panel.inlineSpans = append([]*paperdoc.Span{panel.image}, segments[index]...)
		}
	}
	for _, segment := range segments[len(panels):] {
		last.inlineSpans = append(last.inlineSpans, segment...)
	}
}

// miniCaptionedRun renders a panel run that reaches an interior float_caption:
// the segments, side by side or stacked.
func (e *exporter) miniCaptionedRun(parts []*paperdoc.Node, index int, skipID string, group *miniGroup) ([]string, int, bool) {
	segments, position, ok := e.miniSegments(parts, index, skipID, group)
	if !ok || len(segments) < 2 {
		return nil, 0, false
	}
	if e.miniSegmentsSideBySide(segments) {
		return []string{e.miniSegmentGrid(segments)}, position - index, true
	}
	blocks := []string{}
	for _, segment := range segments {
		blocks = append(blocks, e.miniGroupBlocks(segment.group)...)
		if segment.caption == nil {
			continue
		}
		if text := e.miniCaptionText(segment.caption); text != "" {
			blocks = append(blocks, text)
		}
	}
	return blocks, position - index, true
}

// miniSegments chains the panel groups of a run, each ended by an interior
// caption, and returns them with the position after the run.
func (e *exporter) miniSegments(parts []*paperdoc.Node, index int, skipID string, group *miniGroup) ([]*miniSegment, int, bool) {
	segments := []*miniSegment{}
	position := index
	current := group
	for {
		segment := &miniSegment{group: current}
		next := position + current.consumed
		if next < len(parts) && parts[next].Type == "float_caption" && parts[next].ID != skipID {
			segment.caption = parts[next]
			next++
		}
		segments = append(segments, segment)
		if segment.caption == nil {
			return segments, next, true
		}
		nextGroup, _, parsed := e.miniParseGroup(parts, next, skipID)
		if !parsed {
			return nil, 0, false
		}
		current = nextGroup
		position = next
	}
}

// miniRefWidth is the width lone panels pack against: the widest image the
// document records (a full-width figure shows the LaTeX text width), and
// never less than the Typst text width. Panels LaTeX set side by side in a
// figure* float are half of that wider width, so packing against the Typst
// width alone stacked them (papers6/0360 Fig. 1 at 260.79pt each).
func (e *exporter) miniRefWidth() float64 {
	if e.miniRef > 0 && !e.wideNow {
		return e.miniRef
	}
	ref := e.miniContainerWidth()
	if e.document != nil {
		for _, node := range e.document.Nodes {
			for _, span := range node.Content {
				if span.Type == "image" && span.WidthSP != nil {
					ref = max(ref, rubyRound(geometry.SPToBP(float64(*span.WidthSP))))
				}
			}
		}
	}
	if !e.wideNow {
		e.miniRef = ref
	}
	return ref
}

// packMiniLone packs lone panels into rows against ref: a row holds panels
// while their recorded widths sum to ref (with a tenth tolerance for the
// gutter LaTeX's \hfill absorbs), then the grid scales the row to the Typst
// text width. Full-width panels (each the text width) stay one per row, as
// LaTeX set them.
func packMiniLone(panels []*miniPanel, ref float64) [][]*miniPanel {
	rows := [][]*miniPanel{}
	row := []*miniPanel{}
	width := 0.0
	for _, panel := range panels {
		if len(row) > 0 && width+panel.width > ref*1.1 {
			rows = append(rows, row)
			row, width = nil, 0
		}
		row = append(row, panel)
		width += panel.width
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	return rows
}

// miniParseGroup parses the panel run at parts[index], stopping at the
// float's caption (skipID), at an interior caption, or at the first part
// that is no panel. It renders nothing.
func (e *exporter) miniParseGroup(parts []*paperdoc.Node, index int, skipID string) (*miniGroup, int, bool) {
	group := &miniGroup{}
	lone := []*miniPanel{}
	flush := func() {
		if len(lone) > 0 {
			group.rows = append(group.rows, packMiniLone(lone, e.miniRefWidth())...)
			lone = nil
		}
	}
	at := index
	for at < len(parts) {
		part := parts[at]
		if part.ID == skipID || part.Type == "float_caption" {
			break
		}
		if row, count, ok := e.miniRowPanelGroup(parts, at, skipID); ok {
			flush()
			group.rows = append(group.rows, row)
			group.panels += len(row)
			at += count
			continue
		}
		if panel, count, ok := e.miniLonePanel(parts, at, skipID); ok {
			lone = append(lone, panel)
			group.panels++
			at += count
			continue
		}
		break
	}
	flush()
	group.consumed = at - index
	return group, at, group.panels > 0
}

// miniPanelBlocks is the floatBody hook for minipage panels: the rendered
// blocks for the panel run at parts[index] and how many parts it consumes.
// A run reaching an interior float_caption is parsed segment by segment
// (papers/1174's two minipage columns, papers/0097's stacked captioned
// pairs): segments stand side by side when each is a column of the same
// float and the columns together fit the float's width, stacked otherwise;
// a non-final segment's caption prints as text under it instead of running
// into the subcaptions. Without an interior caption a run is claimed when
// it holds two or more panels, or one panel with several subcaptions --
// the forms T13's panelRows left stacked or run together.
func (e *exporter) miniPanelBlocks(parts []*paperdoc.Node, index int, skipID string) ([]string, int, bool) {
	group, end, ok := e.miniParseGroup(parts, index, skipID)
	if !ok {
		return nil, 0, false
	}
	if end < len(parts) && parts[end].Type == "float_caption" && parts[end].ID != skipID {
		return e.miniCaptionedRun(parts, index, skipID, group)
	}
	if group.panels >= 2 || miniGroupMultiSubcap(group) {
		return e.miniGroupBlocks(group), group.consumed, true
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
func (e *exporter) miniSegmentsSideBySide(segments []*miniSegment) bool {
	ref := e.miniRefWidth()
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
	return total <= e.miniContainerWidth() || (allSubcap && total <= 1.25*ref)
}

// miniCaptionText is an interior caption printed whole (head included), its
// labels placed where it stands.
func (e *exporter) miniCaptionText(caption *paperdoc.Node) string {
	parts := []string{}
	if anchors := e.anchors(caption); anchors != "" {
		parts = append(parts, anchors)
	}
	for _, id := range caption.Children {
		if text := strip(e.paragraph(e.node(id))); text != "" {
			parts = append(parts, text)
		}
	}
	return joinPresent(" ", parts...)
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
	gutters := panelGutterPt * float64(len(widths)-1)
	if sum <= 0 || sum+gutters <= available {
		return out
	}
	scale := (available - gutters) / sum
	for index, width := range widths {
		out[index] = rubyRound(width * scale)
	}
	return out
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

func (e *exporter) miniGroupBlocks(group *miniGroup) []string {
	blocks := []string{}
	for _, row := range group.rows {
		widths := make([]float64, len(row))
		for index, panel := range row {
			widths[index] = panel.width
		}
		// A model row wider than the recorded reference was several LaTeX rows
		// (stacked or wrapped panels in one paragraph): split it at the
		// recorded widths rather than scaling every panel down (figures.go).
		ref := e.recordedRefWidth(e.miniContainerWidth())
		for _, chunk := range panelRowChunks(widths, ref) {
			subRow := make([]*miniPanel, len(chunk))
			subWidths := make([]float64, len(chunk))
			for index, panelIndex := range chunk {
				subRow[index] = row[panelIndex]
				subWidths[index] = widths[panelIndex]
			}
			blocks = append(blocks, e.miniPanelRowGrid(subRow, fitWidths(subWidths, e.miniContainerWidth())))
		}
	}
	return blocks
}

// miniGroupBlocksScaled is a segment's rows at a further scale (its column
// in a side-by-side segment grid is narrower than the text width).
func (e *exporter) miniGroupBlocksScaled(group *miniGroup, scale float64) []string {
	blocks := []string{}
	for _, row := range group.rows {
		widths := make([]float64, len(row))
		for index, panel := range row {
			widths[index] = rubyRound(panel.width * scale)
		}
		blocks = append(blocks, e.miniPanelRowGrid(row, widths))
	}
	return blocks
}

// miniSegmentGrid is the side-by-side columns of a multi-caption float: one
// grid at the segments' widths scaled to the text width, each column its
// panels over its subcaptions over its interior caption. The float's own
// caption (the last segment's) prints below the grid.
func (e *exporter) miniSegmentGrid(segments []*miniSegment) string {
	widths := make([]float64, len(segments))
	for index, segment := range segments {
		widths[index] = miniGroupWidth(segment.group)
	}
	columns := fitWidths(widths, e.miniContainerWidth())
	cells := make([]string, len(segments))
	for index, segment := range segments {
		scale := 1.0
		if widths[index] > 0 {
			scale = columns[index] / widths[index]
		}
		parts := e.miniGroupBlocksScaled(segment.group, scale)
		if segment.caption != nil {
			if text := e.miniCaptionText(segment.caption); text != "" {
				parts = append(parts, text)
			}
		}
		cells[index] = "[" + joinPresent("\n", parts...) + "]"
	}
	columnArgs := make([]string, len(columns))
	for index, width := range columns {
		columnArgs[index] = formatPoints(width)
	}
	return "#grid(columns: (" + strings.Join(columnArgs, ", ") + ",), column-gutter: " +
		formatPoints(panelGutterPt) + ", " + strings.Join(cells, ", ") + ")"
}

// miniPanelRowGrid is one panel row: a grid at the given column widths,
// each panel its image over its subcaption, centred as LaTeX centres it.
func (e *exporter) miniPanelRowGrid(row []*miniPanel, colWidths []float64) string {
	columns := make([]string, len(row))
	cells := make([]string, len(row))
	for index, panel := range row {
		columns[index] = formatPoints(colWidths[index])
		cells[index] = "[" + e.miniPanelCell(panel, colWidths[index]) + "]"
	}
	return "#grid(columns: (" + strings.Join(columns, ", ") + ",), column-gutter: " +
		formatPoints(panelGutterPt) + ", " + strings.Join(cells, ", ") + ")"
}

func (e *exporter) miniPanelCell(panel *miniPanel, colWidth float64) string {
	return "#align(center)[" + e.miniPanelBody(panel, colWidth) + "]"
}

func (e *exporter) miniPanelBody(panel *miniPanel, colWidth float64) string {
	parts := []string{}
	if panel.inlineSpans != nil {
		body := strip(e.inline(scaledSpans(panel.inlineSpans, panel.image, colWidth), panel.node.ID, 0))
		if panel.anchors {
			body = joinPresent(" ", e.anchors(panel.node), body)
		}
		parts = append(parts, body)
	} else {
		image := e.image(scaledImageSpan(panel.image, colWidth))
		parts = append(parts, joinPresent(" ", e.anchors(panel.node), image))
	}
	if len(panel.subcapParas) == 1 {
		parts = append(parts, strip(e.paragraph(panel.subcapParas[0])))
	} else if len(panel.subcapParas) > 1 {
		// Several subcaptions under one panel stand side by side under it
		// (papers/1174's "(a) Intel" "(b) AMD" under the minipage image).
		cells := make([]string, len(panel.subcapParas))
		for index, para := range panel.subcapParas {
			cells[index] = "[" + strip(e.paragraph(para)) + "]"
		}
		parts = append(parts, "#grid(columns: ("+strings.Repeat("1fr, ", len(cells))+
			"), column-gutter: "+formatPoints(panelGutterPt)+", "+strings.Join(cells, ", ")+")")
	}
	if panel.subcapSpans != nil {
		body := strip(e.inline(panel.subcapSpans, panel.subcapOwner.ID, 0))
		if panel.subcapAnchors {
			body = joinPresent(" ", e.anchors(panel.subcapOwner), body)
		}
		parts = append(parts, body)
	}
	return joinPresent("\n", parts...)
}
