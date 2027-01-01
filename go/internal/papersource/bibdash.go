package papersource

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/nativetrace"
	"github.com/sarielhp/relatex/internal/overload"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
)

// Bibliography entries by the same author often draw a horizontal rule via leaders (\bysame,
// \leavevmode\hbox to3em{\hrulefill}\thinspace), which the collector leaves out of the flow
// stream (decision 059). When the PDF paints a thin horizontal rule in the entry's opening gap
// before its body text, recover it as a painted rule span at its exact printed size and baseline.

type bibCandidate struct {
	node       *paperdoc.Node
	entry      *paperdoc.CitationEntry
	labelRunes int
	labelSpan  int
	labelByte  int
	labelled   bool
}

type bibGlyph struct {
	left, right, y float64
	runes          int
}

type bibLine struct {
	page     int
	y        float64
	fontSize float64
	glyphs   []bibGlyph
}

type pdfHorizRule struct {
	left, top, right, bottom float64
	color                    string
}

func (s *Source) recoverBibDashes(document *paperdoc.Document, index *ownerIndex) error {
	candidates := bibDashCandidates(document)
	if len(candidates) == 0 {
		return nil
	}
	neededPages, ownerToBlock := bibCandidateLookup(candidates, s.blockPages)
	lines, pageGlyphs, err := s.collectBibLines(neededPages, ownerToBlock, index)
	if err != nil {
		return err
	}
	tracePages := bibPagesWithGaps(candidates, lines)
	if len(tracePages) == 0 {
		return nil
	}
	rulesByPage := s.traceHorizontalRules(tracePages)
	if len(rulesByPage) == 0 {
		return nil
	}
	for id, cand := range candidates {
		line := lines[id]
		if line == nil {
			continue
		}
		rule, ok := matchBibDashRule(cand, line, pageGlyphs[line.page], rulesByPage[line.page])
		if ok {
			insertBibDashRule(cand.node, cand, rule)
		}
	}
	return nil
}

func bibDashCandidates(document *paperdoc.Document) map[string]bibCandidate {
	graph := paperdoc.CitationGraphFromMap(document.Citations)
	if graph == nil || len(graph.Entries) == 0 {
		return nil
	}
	out := map[string]bibCandidate{}
	for _, entry := range graph.Entries {
		if len(entry.Blocks) == 0 {
			continue
		}
		node := document.Nodes[entry.Blocks[0]]
		if node == nil || node.Type != "paragraph" || len(node.Content) == 0 {
			continue
		}
		spanIdx, byteIdx, runes, labelled := findBibLabelEnd(node.Content, entry.Number)
		if alreadyHasBibDash(node.Content, spanIdx, byteIdx) {
			continue
		}
		out[node.ID] = bibCandidate{
			node: node, entry: entry,
			labelRunes: runes, labelSpan: spanIdx, labelByte: byteIdx, labelled: labelled,
		}
	}
	return out
}

func bibCandidateLookup(candidates map[string]bibCandidate, blockPages map[string]int64) (map[int]bool, map[string]string) {
	pages := map[int]bool{}
	owners := map[string]string{}
	for id, cand := range candidates {
		owners[id] = id
		for _, span := range cand.node.Content {
			if span != nil && span.Type == "math" && span.Node != nil {
				owners[*span.Node] = id
			}
		}
		if page := int(blockPages[nodeInspectionKey(cand.node)]); page > 0 {
			pages[page] = true
		}
	}
	return pages, owners
}

func findBibLabelEnd(content []*paperdoc.Span, number string) (spanIdx, byteIdx, runes int, labelled bool) {
	num := strings.TrimSpace(number)
	if num == "" {
		return 0, 0, 0, false
	}
	forms := []string{"[" + num + "]", "(" + num + ")", num + ".", num}
	var joined strings.Builder
	type piece struct{ idx, start int }
	var pieces []piece
	for i, span := range content {
		if span == nil || span.Type != "text" || span.Text == nil {
			break
		}
		pieces = append(pieces, piece{i, joined.Len()})
		joined.WriteString(*span.Text)
		if joined.Len() > len(num)+16 {
			break
		}
	}
	raw := joined.String()
	lead := len(raw) - len(strings.TrimLeftFunc(raw, unicode.IsSpace))
	for _, form := range forms {
		if !strings.HasPrefix(raw[lead:], form) {
			continue
		}
		end := lead + len(form)
		for _, last := range slices.Backward(pieces) {
			if end > last.start {
				return last.idx, end - last.start, nonSpaceRunes(form), true
			}
		}
	}
	return 0, 0, 0, false
}

func nonSpaceRunes(text string) int {
	n := 0
	for _, r := range text {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

func alreadyHasBibDash(content []*paperdoc.Span, spanIdx, byteIdx int) bool {
	if spanIdx < len(content) {
		if sp := content[spanIdx]; sp != nil && sp.Type == "text" && sp.Text != nil {
			if rest := strings.TrimLeftFunc((*sp.Text)[byteIdx:], unicode.IsSpace); rest != "" {
				return startsWithDash(rest)
			}
		}
	}
	for i := spanIdx + 1; i < len(content); i++ {
		sp := content[i]
		if sp == nil {
			continue
		}
		if sp.Type == "rule" {
			return true
		}
		if sp.Type == "text" && sp.Text != nil {
			if rest := strings.TrimLeftFunc(*sp.Text, unicode.IsSpace); rest != "" {
				return startsWithDash(rest)
			}
			continue
		}
		return false
	}
	return false
}

func startsWithDash(text string) bool {
	r, _ := utf8.DecodeRuneInString(text)
	return r == '—' || r == '–' || r == '―' || r == '_'
}

func (s *Source) collectBibLines(neededPages map[int]bool, owners map[string]string, index *ownerIndex) (map[string]*bibLine, map[int][]bibGlyph, error) {
	lines := map[string]*bibLine{}
	pageGlyphs := map[int][]bibGlyph{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		if len(neededPages) > 0 && !neededPages[page.Page] {
			return true, nil
		}
		if !wholeGlyphs(page) || len(page.Glyphs.Formula) != len(page.Glyphs.Text) {
			return true, nil
		}
		collectBibPage(page, owners, index, lines, pageGlyphs)
		return true, nil
	})
	return lines, pageGlyphs, err
}

func collectBibPage(page glyphMapPage, owners map[string]string, index *ownerIndex, lines map[string]*bibLine, pageGlyphs map[int][]bibGlyph) {
	g := page.Glyphs
	pictures := pictureColumn(page)
	var x, y int64
	for at := range g.Text {
		x, y = x+g.DX[at], y+g.DY[at]
		if g.Flags[at]&unknownPosition != 0 || (len(pictures) > at && pictures[at] > 0) {
			continue
		}
		if _, moved := page.Matrices[strconv.Itoa(at+1)]; moved {
			continue
		}
		metric := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
		if len(metric) == 0 {
			continue
		}
		glyph := bibGlyph{
			left: bigPoints(x), right: bigPoints(x + metric[0]), y: bigPoints(y),
			runes: nonSpaceRunes(g.Text[at]),
		}
		pageGlyphs[page.Page] = append(pageGlyphs[page.Page], glyph)
		owner := index.owner(page.Page, g.Formula[at], g.Owner[at], g.Slot[at], g.Text[at])
		blockID, tracked := owners[owner]
		if !tracked || glyph.runes == 0 {
			continue
		}
		line := lines[blockID]
		if line == nil {
			size := bigPoints(page.Fonts[strconv.FormatInt(g.Font[at], 10)].Size)
			if size <= 0 {
				size = 10
			}
			line = &bibLine{page: page.Page, y: glyph.y, fontSize: size}
			lines[blockID] = line
		}
		if line.page == page.Page && math.Abs(glyph.y-line.y) <= 3.0 {
			line.glyphs = append(line.glyphs, glyph)
		}
	}
}

func bibPagesWithGaps(candidates map[string]bibCandidate, lines map[string]*bibLine) []int {
	seen := map[int]bool{}
	for id, cand := range candidates {
		line := lines[id]
		if line == nil || len(line.glyphs) == 0 {
			continue
		}
		if _, _, ok := bibEntryGap(cand, line); ok {
			seen[line.page] = true
		}
	}
	pages := make([]int, 0, len(seen))
	for p := range seen {
		pages = append(pages, p)
	}
	slices.Sort(pages)
	return pages
}

func bibEntryGap(cand bibCandidate, line *bibLine) (left, right float64, ok bool) {
	if !cand.labelled {
		first := line.glyphs[0].left
		return first - float64(8*line.fontSize), first, true
	}
	seen := 0
	for i, g := range line.glyphs {
		seen += g.runes
		if seen >= cand.labelRunes && i+1 < len(line.glyphs) {
			next := line.glyphs[i+1]
			if next.left-g.right >= 4.0 {
				return g.right, next.left, true
			}
			return 0, 0, false
		}
	}
	return 0, 0, false
}

func (s *Source) traceHorizontalRules(pages []int) map[int][]pdfHorizRule {
	if data := s.tracePages(pages); data != nil {
		return parseTraceHorizontalRules(data)
	}
	return nil
}

// tracePages is mutool's trace of some pages of the ordinary PDF, nil when there is none.
func (s *Source) tracePages(pages []int) []byte {
	pdf, err := s.pdf()
	if err != nil || pdf == "" {
		return nil
	}
	mutool := command.Resolve("mutool")
	if mutool == "" {
		return nil
	}
	specs := make([]string, len(pages))
	for i, p := range pages {
		specs[i] = strconv.Itoa(p)
	}
	args := command.MutoolDrawCommand(mutool, "-F", "trace", "-o", "-", pdf, strings.Join(specs, ","))
	cmd := overload.Command(args[0], args[1:]...)
	cmd.Env = command.Environment(nil)
	var out bytes.Buffer
	cmd.Stdout = &out
	if cmd.Run() != nil {
		return nil
	}
	overload.Hold()
	return out.Bytes()
}

func parseTraceHorizontalRules(data []byte) map[int][]pdfHorizRule {
	root, err := nativetrace.ParseTree(data)
	if err != nil {
		return nil
	}
	out := map[int][]pdfHorizRule{}
	for _, pageNode := range root.Descendants("page") {
		num, err := strconv.Atoi(pageNode.Attrs["number"])
		if err != nil || num <= 0 {
			continue
		}
		for _, child := range pageNode.Descendants("stroke_path") {
			if rule, ok := tracePathRule(child, true); ok {
				out[num] = append(out[num], rule)
			}
		}
		for _, child := range pageNode.Descendants("fill_path") {
			if rule, ok := tracePathRule(child, false); ok {
				out[num] = append(out[num], rule)
			}
		}
	}
	return out
}

func tracePathRule(el *nativetrace.Node, stroked bool) (pdfHorizRule, bool) {
	matrix := nativetrace.Floats(el.Attrs["transform"])
	if len(matrix) < 6 {
		return pdfHorizRule{}, false
	}
	pts, ok := pathPoints(el, matrix)
	if !ok || (stroked && (len(pts) < 2 || len(pts) > 3)) || (!stroked && (len(pts) < 4 || len(pts) > 5)) {
		return pdfHorizRule{}, false
	}
	left, top, right, bottom := pts[0][0], pts[0][1], pts[0][0], pts[0][1]
	for _, p := range pts[1:] {
		left, top = min(left, p[0]), min(top, p[1])
		right, bottom = max(right, p[0]), max(bottom, p[1])
	}
	if stroked {
		if bottom-top >= 0.05 {
			return pdfHorizRule{}, false
		}
		lw, err := strconv.ParseFloat(strings.TrimSpace(el.Attrs["linewidth"]), 64)
		if err != nil || lw <= 0 {
			return pdfHorizRule{}, false
		}
		half := float64(lw * math.Hypot(matrix[0], matrix[1]) / 2)
		top, bottom = top-half, bottom+half
	}
	width, height := right-left, bottom-top
	if width < 4.0 || height <= 0 || height > 3.0 || width < 3*height {
		return pdfHorizRule{}, false
	}
	color := traceRuleColor(el.Attrs)
	return pdfHorizRule{left: left, top: top, right: right, bottom: bottom, color: color}, true
}

func pathPoints(el *nativetrace.Node, m []float64) ([][2]float64, bool) {
	var pts [][2]float64
	for _, child := range el.Children {
		switch child.Name {
		case "moveto", "lineto":
			x, err1 := strconv.ParseFloat(child.Attrs["x"], 64)
			y, err2 := strconv.ParseFloat(child.Attrs["y"], 64)
			if err1 != nil || err2 != nil {
				return nil, false
			}
			pts = append(pts, [2]float64{float64(m[0]*x) + float64(m[2]*y) + m[4], float64(m[1]*x) + float64(m[3]*y) + m[5]})
		case "curveto":
			return nil, false
		}
	}
	return pts, true
}

func traceRuleColor(attrs map[string]string) string {
	space, raw := attrs["colorspace"], attrs["color"]
	if space == "" || raw == "" {
		return ""
	}
	hex, ok := pdfpaint.InkHex(space, strings.Fields(raw))
	if !ok || hex == "#000000" {
		return ""
	}
	return hex
}

func matchBibDashRule(cand bibCandidate, line *bibLine, glyphs []bibGlyph, rules []pdfHorizRule) (*paperdoc.Span, bool) {
	gapLeft, gapRight, ok := bibEntryGap(cand, line)
	if !ok || len(rules) == 0 {
		return nil, false
	}
	var best *pdfHorizRule
	for i := range rules {
		r := &rules[i]
		if !ruleFitsBibGap(r, cand.labelled, line, gapLeft, gapRight) {
			continue
		}
		if ruleOverlapsGlyph(r, line, glyphs) {
			continue
		}
		if best == nil || r.right > best.right {
			best = r
		}
	}
	if best == nil {
		return nil, false
	}
	return pdfRuleToSpan(*best, line.y), true
}

func ruleFitsBibGap(r *pdfHorizRule, labelled bool, line *bibLine, gapLeft, gapRight float64) bool {
	if r.top < line.y-line.fontSize || r.bottom > line.y+float64(0.35*line.fontSize) {
		return false
	}
	if r.right > gapRight+1.5 {
		return false
	}
	if labelled {
		return r.left >= gapLeft-1.5
	}
	return gapRight-r.right <= line.fontSize
}

func ruleOverlapsGlyph(r *pdfHorizRule, line *bibLine, glyphs []bibGlyph) bool {
	for _, g := range glyphs {
		if math.Abs(g.y-line.y) > 0.6*line.fontSize {
			continue
		}
		if g.right > r.left+0.5 && g.left < r.right-0.5 {
			return true
		}
	}
	return false
}

func pdfRuleToSpan(r pdfHorizRule, baselineY float64) *paperdoc.Span {
	widthSP := geometry.BPToSP(r.right - r.left)
	thickSP := max(geometry.BPToSP(r.bottom-r.top), int64(1))
	depthBP := r.bottom - baselineY
	if math.Abs(depthBP) < 0.05 {
		depthBP = 0
	}
	depthSP := geometry.BPToSP(depthBP)
	heightSP := thickSP - depthSP
	span := &paperdoc.Span{Type: "rule", WidthSP: &widthSP, HeightSP: &heightSP, DepthSP: &depthSP}
	if r.color != "" {
		color := r.color
		span.Color = &color
	}
	return span
}

func insertBibDashRule(node *paperdoc.Node, cand bibCandidate, rule *paperdoc.Span) {
	if !cand.labelled {
		node.Content = append([]*paperdoc.Span{rule}, node.Content...)
		return
	}
	span := node.Content[cand.labelSpan]
	text := *span.Text
	before := text[:cand.labelByte]
	after := strings.TrimLeftFunc(text[cand.labelByte:], unicode.IsSpace)
	out := make([]*paperdoc.Span, 0, len(node.Content)+3)
	out = append(out, node.Content[:cand.labelSpan]...)
	labelCopy := *span
	labelCopy.Text = &before
	out = append(out, &labelCopy)
	space := " "
	out = append(out, &paperdoc.Span{Type: "text", Text: &space}, rule)
	tail := node.Content[cand.labelSpan+1:]
	if after != "" {
		restCopy := *span
		restCopy.Text = &after
		out = append(out, &restCopy)
	} else if len(tail) > 0 && tail[0] != nil && tail[0].Type == "text" && tail[0].Text != nil {
		trimmed := strings.TrimLeftFunc(*tail[0].Text, unicode.IsSpace)
		if trimmed == "" {
			tail = tail[1:]
		} else if trimmed != *tail[0].Text {
			nextCopy := *tail[0]
			nextCopy.Text = &trimmed
			out = append(out, &nextCopy)
			tail = tail[1:]
		}
	}
	out = append(out, tail...)
	node.Content = out
}
