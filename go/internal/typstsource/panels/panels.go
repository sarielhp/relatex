package panels

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/code"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"regexp"
	"slices"
	"strconv"
	"strings"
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
	beside        bool             // LaTeX printed it beside the panel before it (besidePrevious)
}

// captioned: a subcaption of its own paragraph follows the picture's.
func (p *miniPanel) captioned() bool {
	return len(p.subcapParas) > 0 || p.subcapSpans != nil
}

func (p *miniPanel) hasSubcap() bool {
	if p.captioned() {
		return true
	}
	for _, span := range p.inlineSpans {
		if span != p.image && span.Type == "text" && strtext.Strip(strtext.PtrText(span.Text)) != "" {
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
func miniSubcapPara(env core.Env, facts *Facts, node *paperdoc.Node) bool {
	if node.Type != "paragraph" || facts.inBibliography(node.ID) || facts.HeadSkip(node.ID) > 0 {
		return false
	}
	if facts.isHeading(node.ID) || code.AlgorithmParagraph(env, node) {
		return false
	}
	for _, span := range node.Content {
		switch span.Type {
		case "text", "math", "reference":
		default:
			return false
		}
	}
	text := strtext.Strip(markup.Plain(node))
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
	words := spansPlainText(spans)
	for _, span := range spans {
		if span.Type != "text" {
			current = append(current, span)
			continue
		}
		text := strtext.PtrText(span.Text)
		for {
			loc := acceptedMarker(text, expect, current)
			if loc == nil {
				if text != "" {
					current = append(current, markup.WithText(span, text))
				}
				break
			}
			if loc[0] > 0 {
				current = append(current, markup.WithText(span, text[:loc[0]]))
			}
			segments = append(segments, current)
			labels = append(labels, label)
			label = text[loc[0]:loc[1]]
			expect = nextSubcapLabel(label, words)
			current = []*paperdoc.Span{markup.WithText(span, label)}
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
			if strtext.Strip(text[:start]) == "" && strtext.Strip(spansPlainText(current)) == "" {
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
// number or roman numeral; "" when the form is unknown (no further split). (i), (v) and (x) are letters and numerals: words, the whole
// text, tells which by the label that follows.
func nextSubcapLabel(marker, words string) string {
	inner := strings.TrimSuffix(strings.TrimPrefix(marker, "("), ")")
	roman := nextRomanLabel(inner)
	switch {
	case roman != "" && len(inner) == 1 && strings.Contains(words, roman) && !strings.Contains(words, "("+string(inner[0]+1)+")"):
		return roman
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
	}
	return roman
}

func nextRomanLabel(numeral string) string {
	at := slices.Index(romanLabels, numeral)
	if at < 0 || at+1 == len(romanLabels) {
		return ""
	}
	return "(" + romanLabels[at+1] + ")"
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
			builder.WriteString(strtext.PtrText(span.Text))
		}
	}
	return builder.String()
}

// usableSegments drops a leading segment holding only whitespace before the
// first marker (the space before "(a)" in " (a) Intel").
func usableSegments(segments [][]*paperdoc.Span, labels []string) ([][]*paperdoc.Span, []string) {
	for len(segments) > 1 && labels[0] == "" && strtext.Strip(spansPlainText(segments[0])) == "" {
		segments, labels = segments[1:], labels[1:]
	}
	return segments, labels
}

// miniLonePanel is a lone image paragraph at parts[index] with the
// subcaption paragraphs after it: every following marker paragraph (one per
// panel in a subfigure row, several under one wide image in papers/1174),
// or T13's single short caption paragraph where no marker opens it.
func miniLonePanel(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string) (*miniPanel, int, bool) {
	node := parts[index]
	images, eligible := panelParagraph(ctx, env, facts, node)
	if !eligible || len(images) != 1 {
		return nil, 0, false
	}
	panel := &miniPanel{node: node, image: images[0], width: ctx.ImageWidthPt(images[0])}
	if inlineSubcapSpans(node.Content, images[0]) != nil {
		panel.inlineSpans = node.Content
		panel.anchors = true
	}
	consumed := 1
	for next := index + 1; next < len(parts); next++ {
		part := parts[next]
		if part.ID == skipID || part.Type == "float_caption" || !miniSubcapPara(env, facts, part) {
			break
		}
		panel.subcapParas = append(panel.subcapParas, part)
		consumed++
	}
	if len(panel.subcapParas) == 0 {
		if caption := panelCaption(ctx, env, facts, parts, index, skipID); caption != nil {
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
func miniRowPanelGroup(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string) ([]*miniPanel, int, bool) {
	node := parts[index]
	images, eligible := panelParagraph(ctx, env, facts, node)
	if !eligible || len(images) < 2 {
		return nil, 0, false
	}
	panels := miniRowPanels(ctx, node)
	if len(panels) == 0 {
		return nil, 0, false
	}
	miniRedistributeTail(panels)
	if index+1 < len(parts) {
		next := parts[index+1]
		if next.ID != skipID && next.Type != "float_caption" && miniSubcapPara(env, facts, next) {
			if rows, ok := placedRows(ctx, facts, node, images); ok && len(rows) == len(images) {
				miniAssignSubcaps(panels[len(panels)-1:], next) // a column of pictures has its caption under the last
				return panels, 2, true
			}
			miniAssignSubcaps(panels, next)
			return panels, 2, true
		}
	}
	return panels, 1, true
}

// miniRowPanels is the panels of a row paragraph, one per image.
func miniRowPanels(ctx *core.Ctx, node *paperdoc.Node) []*miniPanel {
	panels := []*miniPanel{}
	for _, fp := range rowPanels(ctx, node) {
		panel := &miniPanel{node: node, inlineSpans: fp.spans, width: fp.width, anchors: fp.anchors, beside: fp.beside}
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
func miniRedistributeTail(panels []*miniPanel) {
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
	// Fewer segments than panels do not say which panels they caption: the row stays as the model has it.
	if len(segments) < 2 || len(segments) < len(panels) || labels[0] == "" {
		return
	}
	for _, panel := range panels[:len(panels)-1] {
		for _, span := range panel.inlineSpans {
			if span.Type == "text" && strtext.Strip(strtext.PtrText(span.Text)) != "" {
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
func miniCaptionedRun(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string, group *miniGroup) ([]string, int, bool) {
	segments, position, ok := miniSegments(ctx, env, facts, parts, index, skipID, group)
	if !ok || len(segments) < 2 {
		return nil, 0, false
	}
	if miniSegmentsSideBySide(ctx, env, facts, segments) {
		return []string{miniSegmentGrid(ctx, env, segments)}, position - index, true
	}
	blocks := []string{}
	for _, segment := range segments {
		blocks = append(blocks, miniGroupBlocks(ctx, env, facts, segment.group)...)
		if segment.caption == nil {
			continue
		}
		if text := miniCaptionText(ctx, env, segment.caption); text != "" {
			blocks = append(blocks, text)
		}
	}
	return blocks, position - index, true
}

// miniSegments chains the panel groups of a run, each ended by an interior
// caption, and returns them with the position after the run.
func miniSegments(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string, group *miniGroup) ([]*miniSegment, int, bool) {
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
		nextGroup, _, parsed := miniParseGroup(ctx, env, facts, parts, next, skipID)
		if !parsed {
			return nil, 0, false
		}
		current = nextGroup
		position = next
	}
}

// miniRefWidth is the width lone panels pack against: the float's own
// container width, or a wider recorded image inside the same float when the
// float spans columns (a full-width figure shows the LaTeX text width).
// Panels LaTeX set side by side in a figure* float are half of that wider
// width (papers6/0360 Fig. 1 at 260.79pt each); unrelated floats in the
// document never widen it.
func miniRefWidth(ctx *core.Ctx, env core.Env, facts *Facts, first *paperdoc.Node) float64 {
	ref := ctx.MiniContainerWidth(env)
	if first == nil {
		return ref
	}
	float := enclosingFloat(ctx, facts, first.ID)
	if columnFloat(ctx, facts, first.ID) || !floatSpansColumns(ctx, facts, float) {
		return ref
	}
	return max(ref, floatImageWidth(ctx, float))
}

// packMiniLone packs lone panels into rows against ref: a row holds panels
// while their recorded widths sum to ref, then the grid scales the row to the
// Typst text width. LaTeX breaks the line before a panel that would overflow
// it, so no tolerance is added: six 0.26\textwidth subfigures are LaTeX's two
// rows of three, not four and two. Full-width panels (each the text width)
// stay one per row, as LaTeX set them. A panel LaTeX printed beside the one before it stays in its row.
func packMiniLone(panels []*miniPanel, ref float64) [][]*miniPanel {
	rows := [][]*miniPanel{}
	row := []*miniPanel{}
	width := 0.0
	for _, panel := range panels {
		// Widths and ref are rounded to the hundredth of a point (ImageWidthPt, miniRefWidth):
		// allow half a hundredth per rounded operand, so a row whose recorded widths sum exactly
		// to the recorded reference (two 261.765pt halves of 523.53pt) does not split on rounding.
		slack := float64(0.005*float64(len(row)+2)) + floatSlack
		if len(row) > 0 && !panel.beside && width+panel.width > ref+slack {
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
func miniParseGroup(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string) (*miniGroup, int, bool) {
	group := &miniGroup{}
	lone := []*miniPanel{}
	flush := func() {
		if len(lone) > 0 {
			ref := miniRefWidth(ctx, env, facts, lone[0].node)
			// A column float's panels (by its printed caption) are LaTeX's rows of the column (figures.go).
			if columnFloat(ctx, facts, lone[0].node.ID) {
				ref = ctx.MiniContainerWidth(env)
			}
			group.rows = append(group.rows, packMiniLone(lone, ref)...)
			lone = nil
		}
	}
	at := index
	for at < len(parts) {
		part := parts[at]
		if part.ID == skipID || part.Type == "float_caption" {
			break
		}
		if row, count, ok := miniRowPanelGroup(ctx, env, facts, parts, at, skipID); ok {
			flush()
			group.rows = append(group.rows, row)
			group.panels += len(row)
			at += count
			continue
		}
		if panel, count, ok := miniLonePanel(ctx, env, facts, parts, at, skipID); ok {
			panel.beside = len(lone) > 0 && besidePrevious(ctx, lone[len(lone)-1], panel)
			lone = append(lone, panel)
			group.panels++
			at += count
			continue
		}
		break
	}
	flush()
	placeMiniRows(ctx, facts, group)
	group.consumed = at - index
	return group, at, group.panels > 0
}
