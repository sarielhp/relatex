package papersource

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// Flush-right line tails (\hfill, \hfil, \hspace*{\fill}) detected from the glyph map: a plain
// paragraph line ending at its column's right edge after a wide unstretched gap, in the last line
// of a paragraph or a line ended by a forced break. Marked with an unstyled two-space text span.
const (
	flushGapText     = "  "
	flushEdgeTol     = 2.0
	flushMinGap      = 16.0
	flushMinGapEm    = 1.8
	flushMaxMedianEm = 0.65
	flushMinRatio    = 2.2
	flushDefaultEm   = 10.0
	inchSP           = 4736287
)

type flushGlyph struct {
	left, right, top, bottom, em float64
	formula                      int64
	text                         string
	// beside is whether a glyph whose place is not known stands between this one and the one before it.
	beside bool
}

type flushLine struct {
	node                     string
	skip                     int
	left, right, top, bottom float64
	glyphs                   []flushGlyph
	obstacles                [][4]float64
	unplaced                 bool // whether the last glyph so far has no known place
}

// markFlushRight marks the tails; rooms are the places inside the frames of the paragraphs that have one (framedtext.go).
func (s *Source) markFlushRight(doc *paperdoc.Document, reader *lineReader, columns []reading.Extent, rooms map[string]reading.Extent) error {
	if len(columns) == 0 {
		columns = geometryColumns(doc)
	}
	mathParent := map[string]string{}
	for id, node := range doc.Nodes {
		if node != nil && node.Type == "paragraph" {
			for _, child := range node.Children {
				mathParent[child] = id
			}
		}
	}
	linesByNode := map[string][]flushLine{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		collectFlushLines(page, reader.index, mathParent, linesByNode)
		return true, nil
	})
	if err != nil {
		return err
	}
	skipIDs := flushSkipNodes(doc)
	entries := contentsEntries(doc)
	pageNumbersToEdge(doc, entries, linesByNode)
	numbersApart(doc, entries)
	for id, lines := range linesByNode {
		if entries[id] {
			continue
		}
		if node := doc.Nodes[id]; flushEligible(node, skipIDs) {
			if room, framed := rooms[id]; framed {
				breakFramed(node, lines, reader.texts[id], room)
				applyNodeFlushRight(doc, node, lines, []reading.Extent{room})
				continue
			}
			applyNodeFlushRight(doc, node, lines, columns)
		}
	}
	return nil
}

func flushEligible(node *paperdoc.Node, skipIDs map[string]bool) bool {
	if node == nil || node.Type != "paragraph" || node.Align != nil || len(node.ProgramLines) > 0 || holdsTable(node) {
		return false
	}
	// The paragraphs behind a heading in their line are ordinary ones of its section; only the heading's own has a title (papers2/0232).
	if skipIDs[node.ID] || (node.Semantics != nil && node.Semantics.TitleSpans != nil && node.Semantics.KindIs("heading")) {
		return false
	}
	return len(node.Content) > 0 && node.Content[0].BibliographyEntry == nil
}

func geometryColumns(doc *paperdoc.Document) []reading.Extent {
	g := doc.PageGeometry
	if g == nil {
		return nil
	}
	widthSP := g.ColumnWidthSP
	if widthSP == nil {
		widthSP = g.TextWidthSP
	}
	if widthSP == nil || *widthSP <= 0 {
		return nil
	}
	hOff := int64(0)
	if g.HOffsetSP != nil {
		hOff = *g.HOffsetSP
	}
	var margins []int64
	if g.OddSideMarginSP != nil {
		margins = append(margins, *g.OddSideMarginSP)
	}
	if g.TwoSide != nil && *g.TwoSide && g.EvenSideMarginSP != nil && !slices.Contains(margins, *g.EvenSideMarginSP) {
		margins = append(margins, *g.EvenSideMarginSP)
	}
	var cols []reading.Extent
	w := bigPoints(*widthSP)
	for _, margin := range margins {
		left := bigPoints(inchSP + hOff + margin)
		cols = append(cols, reading.Extent{Left: left, Right: left + w})
		if g.TwoColumn != nil && *g.TwoColumn && g.ColumnSepSP != nil {
			sep := bigPoints(*g.ColumnSepSP)
			cols = append(cols, reading.Extent{Left: left + w + sep, Right: left + 2*w + sep})
		}
	}
	return cols
}

func collectFlushLines(page glyphMapPage, index *ownerIndex, mathParent map[string]string, out map[string][]flushLine) {
	g := page.Glyphs
	size := len(g.Text)
	if !wholeGlyphs(page) || len(g.Formula) != size {
		return
	}
	var obstacles [][4]float64
	for _, list := range [][][]int64{page.Leaders, page.Images, page.Pictures, page.Rasters, page.Drawings} {
		for _, b := range list {
			if len(b) == 4 {
				obstacles = append(obstacles, [4]float64{bigPoints(b[0]), bigPoints(b[1]), bigPoints(b[2]), bigPoints(b[3])})
			}
		}
	}
	var x, y int64
	cur := flushLine{obstacles: obstacles}
	flush := func() {
		if len(cur.glyphs) > 0 && cur.node != "" {
			cur.node, _ = strings.CutSuffix(cur.node, reading.TitleSuffix)
			out[cur.node] = append(out[cur.node], cur)
		}
		cur = flushLine{obstacles: obstacles}
	}
	for at := range size {
		x, y = x+g.DX[at], y+g.DY[at]
		if g.Flags[at]&unknownPosition == 0 && page.Matrices[strconv.Itoa(at+1)] == nil && (at >= len(g.Picture) || g.Picture[at] == 0) {
			addFlushGlyph(&cur, page, at, x, y, index, mathParent)
		} else {
			cur.unplaced = true
		}
		if g.Flags[at]&lineEnd != 0 {
			cur.skip = lineSkip(g.Flags[at])
			flush()
		}
	}
	flush()
}

func addFlushGlyph(cur *flushLine, page glyphMapPage, at int, x, y int64, index *ownerIndex, mathParent map[string]string) {
	g := page.Glyphs
	metric := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
	if len(metric) < 3 {
		return
	}
	em := flushDefaultEm
	if font, ok := page.Fonts[strconv.Itoa(int(g.Font[at]))]; ok && font.Size > 0 {
		em = bigPoints(font.Size)
	}
	fg := flushGlyph{
		left: bigPoints(x), right: bigPoints(x + metric[0]),
		top: bigPoints(y - metric[1]), bottom: bigPoints(y + metric[2]),
		em: em, formula: g.Formula[at], text: g.Text[at], beside: cur.unplaced,
	}
	cur.unplaced = false
	if len(cur.glyphs) == 0 {
		cur.left, cur.right, cur.top, cur.bottom = fg.left, fg.right, fg.top, fg.bottom
	} else {
		cur.left, cur.right = min(cur.left, fg.left), max(cur.right, fg.right)
		cur.top, cur.bottom = min(cur.top, fg.top), max(cur.bottom, fg.bottom)
	}
	cur.glyphs = append(cur.glyphs, fg)
	if cur.node != "" {
		return
	}
	if g.Formula[at] == 0 {
		cur.node = index.owner(page.Page, 0, g.Owner[at], g.Slot[at], g.Text[at])
	} else if mathID := index.formulaNodes[g.Formula[at]]; mathID != "" {
		cur.node = mathParent[mathID]
	}
}

func applyNodeFlushRight(doc *paperdoc.Document, node *paperdoc.Node, pLines []flushLine, columns []reading.Extent) {
	if aloneAtRight(pLines, columns) {
		node.Align = new("right")
		return
	}
	if aloneInMiddle(pLines, columns) {
		node.Align = new(reading.Centred)
		return
	}
	forced := paperdoc.ForcedLines(node.Content)
	targets := matchForcedLines(forced, pLines, doc)
	var rebuilt []*paperdoc.Span
	changed := false
	for fi, spans := range forced {
		if pi := targets[fi]; pi >= 0 {
			if right, ok := detectFlushSplit(pLines[pi], pLines, len(forced) == 1, columns); ok {
				if updated, applied := applySplitToLine(spans, right, doc); applied {
					changed = true
					rebuilt = append(rebuilt, updated...)
					continue
				}
			}
		}
		rebuilt = append(rebuilt, spans...)
	}
	if changed {
		node.Content = rebuilt
	}
}

// aloneAtRight is whether a paragraph is one line that \hfill pushed to the right edge whole: the mark of a proof behind a display. The
// narrowest column around the line counts: a line that fills the second of two columns stands in the right half of the page (papers/0069).
func aloneAtRight(lines []flushLine, columns []reading.Extent) bool {
	if len(lines) != 1 || lines[0].skip != reading.SkipPlain {
		return false
	}
	around := slices.DeleteFunc(slices.Clone(columns), func(column reading.Extent) bool {
		return lines[0].left < column.Left-flushEdgeTol || lines[0].right > column.Right+flushEdgeTol
	})
	if len(around) == 0 {
		return false
	}
	column := slices.MinFunc(around, func(a, b reading.Extent) int { return cmp.Compare(a.Right-a.Left, b.Right-b.Left) })
	return column.Right-lines[0].right <= flushEdgeTol && lines[0].left > (column.Left+column.Right)/2 &&
		!slices.ContainsFunc(lines[0].obstacles, func(box [4]float64) bool {
			return box[0] < lines[0].left && box[3] >= lines[0].top-2 && box[1] <= lines[0].bottom+2
		})
}

func matchForcedLines(forced [][]*paperdoc.Span, pLines []flushLine, doc *paperdoc.Document) []int {
	targets := make([]int, len(forced))
	for i := range targets {
		targets[i] = -1
	}
	if len(pLines) == 0 || len(forced) == 0 {
		return targets
	}
	if len(forced) == 1 {
		targets[0] = len(pLines) - 1
		return targets
	}
	if len(pLines) == len(forced) {
		for i := range forced {
			targets[i] = i
		}
		return targets
	}
	targets[len(forced)-1] = len(pLines) - 1
	cursor := 0
	for fi := 0; fi < len(forced)-1 && cursor < len(pLines)-1; fi++ {
		tail := spansTailSignature(forced[fi], doc)
		for pi := cursor; pi < len(pLines)-1; pi++ {
			if tail != "" && strings.HasSuffix(glyphsSignature(pLines[pi].glyphs), tail) {
				targets[fi], cursor = pi, pi+1
				break
			}
		}
	}
	return targets
}

func spansTailSignature(spans []*paperdoc.Span, doc *paperdoc.Document) string {
	var b strings.Builder
	for _, s := range spans {
		if s == nil || s.LineBreak {
			continue
		}
		if s.Text != nil {
			b.WriteString(compactNorm(*s.Text))
		} else if s.Type == "math" && s.Node != nil {
			if f := mathFormulaID(doc, *s.Node); f > 0 {
				fmt.Fprintf(&b, "<%d>", f)
			}
		}
	}
	text := b.String()
	if len(text) > 16 {
		return text[len(text)-16:]
	}
	return text
}

func glyphsSignature(glyphs []flushGlyph) string {
	var b strings.Builder
	var lastFormula int64
	for _, g := range glyphs {
		if g.formula > 0 {
			if g.formula != lastFormula {
				fmt.Fprintf(&b, "<%d>", g.formula)
				lastFormula = g.formula
			}
			continue
		}
		lastFormula = 0
		b.WriteString(compactNorm(g.text))
	}
	return b.String()
}

func detectFlushSplit(line flushLine, allLines []flushLine, singleForced bool, columns []reading.Extent) ([]flushGlyph, bool) {
	if line.skip != reading.SkipPlain || len(line.glyphs) < 2 || !atColumnRightEdge(line, allLines, singleForced, columns) {
		return nil, false
	}
	bestK, bestGap, gapLeft, gapRight, others := findLineGap(line.glyphs)
	ems := make([]float64, len(line.glyphs))
	for i, g := range line.glyphs {
		ems[i] = g.em
	}
	slices.Sort(ems)
	em := ems[len(ems)/2]
	if bestK <= 0 || bestGap < max(flushMinGapEm*em, flushMinGap) || !unstretchedLine(bestGap, em, others) {
		return nil, false
	}
	blocked := slices.ContainsFunc(line.obstacles, func(b [4]float64) bool {
		return b[2] > gapLeft && b[0] < gapRight && b[3] >= line.top-2 && b[1] <= line.bottom+2
	})
	if blocked {
		return nil, false
	}
	return line.glyphs[bestK:], true
}

func atColumnRightEdge(line flushLine, allLines []flushLine, singleForced bool, columns []reading.Extent) bool {
	for _, col := range columns {
		if line.left >= col.Left-flushEdgeTol && math.Abs(line.right-col.Right) <= flushEdgeTol {
			return true
		}
	}
	if singleForced && len(allLines) >= 2 {
		prev := allLines[len(allLines)-2]
		return prev.skip == reading.SkipPlain && math.Abs(line.right-prev.right) <= flushEdgeTol
	}
	return false
}

func findLineGap(glyphs []flushGlyph) (bestK int, bestGap, gapLeft, gapRight float64, others []float64) {
	n := len(glyphs)
	preMax, sufMin := make([]float64, n), make([]float64, n)
	preMax[0], sufMin[n-1] = glyphs[0].right, glyphs[n-1].left
	for i := 1; i < n; i++ {
		preMax[i] = max(preMax[i-1], glyphs[i].right)
		sufMin[n-1-i] = min(sufMin[n-i], glyphs[n-1-i].left)
	}
	gaps := make([]float64, n)
	for k := 1; k < n; k++ {
		// The room of a glyph without a known place is no gap: a link with invisible blanks (books/0006, \eqref).
		if glyphs[k].beside || glyphs[k].formula != 0 && glyphs[k].formula == glyphs[k-1].formula {
			continue
		}
		if g := sufMin[k] - preMax[k-1]; g > 0 {
			gaps[k] = g
			if g > bestGap {
				bestK, bestGap, gapLeft, gapRight = k, g, preMax[k-1], sufMin[k]
			}
		}
	}
	for k, g := range gaps {
		if k != bestK && g > 0 {
			others = append(others, g)
		}
	}
	return bestK, bestGap, gapLeft, gapRight, others
}

func unstretchedLine(bestGap, em float64, others []float64) bool {
	var wordGaps []float64
	maxOther := 0.0
	for _, g := range others {
		if g >= 0.15*em {
			wordGaps = append(wordGaps, g)
			maxOther = max(maxOther, g)
		}
	}
	if len(wordGaps) == 0 {
		return true
	}
	slices.Sort(wordGaps)
	return wordGaps[len(wordGaps)/2] <= flushMaxMedianEm*em && bestGap >= flushMinRatio*maxOther
}

type rightToken struct {
	formula int64
	runes   []rune
}

func rightTokens(glyphs []flushGlyph) []rightToken {
	var tokens []rightToken
	for _, g := range glyphs {
		if g.formula > 0 {
			if len(tokens) == 0 || tokens[len(tokens)-1].formula != g.formula {
				tokens = append(tokens, rightToken{formula: g.formula})
			}
			continue
		}
		if rs := []rune(compactNorm(g.text)); len(rs) > 0 {
			if len(tokens) > 0 && tokens[len(tokens)-1].formula == 0 {
				tokens[len(tokens)-1].runes = append(tokens[len(tokens)-1].runes, rs...)
			} else {
				tokens = append(tokens, rightToken{runes: rs})
			}
		}
	}
	return tokens
}

func applySplitToLine(spans []*paperdoc.Span, right []flushGlyph, doc *paperdoc.Document) ([]*paperdoc.Span, bool) {
	bodyEnd := len(spans)
	var trailing *paperdoc.Span
	if bodyEnd > 0 && spans[bodyEnd-1].LineBreak {
		trailing = spans[bodyEnd-1]
		bodyEnd--
	}
	body := spans[:bodyEnd]
	if len(body) == 0 || body[len(body)-1].Type == "symbol" {
		return spans, false
	}
	out, ok := insertGapBeforeRight(body, rightTokens(right), doc)
	if !ok {
		return spans, false
	}
	if trailing != nil {
		out = append(out, trailing)
	}
	return out, true
}

func insertGapBeforeRight(body []*paperdoc.Span, tokens []rightToken, doc *paperdoc.Document) ([]*paperdoc.Span, bool) {
	if len(tokens) == 0 {
		return nil, false
	}
	left := tokensLeft{tokens: tokens, size: len(tokens[len(tokens)-1].runes)}
	for si, span := range slices.Backward(body) {
		if paperdoc.BlankSpan(span) {
			continue
		}
		cut, ok := left.take(span, doc)
		if !ok {
			return nil, false
		}
		if len(left.tokens) > 0 {
			continue
		}
		if cut == 0 {
			return finishGapAtBoundary(body, si)
		}
		return splitSpanAt(body, si, cut)
	}
	return nil, false
}

// tokensLeft are the tokens at the right end of a line whose spans are not found yet, and how many runes of the last one are left.
type tokensLeft struct {
	tokens []rightToken
	size   int
}

// take reads a span backwards against the tokens left. It returns the byte of the span's text at which the last token to be found begins, 0
// for the whole span, and false when the span prints something else.
func (t *tokensLeft) take(span *paperdoc.Span, doc *paperdoc.Document) (int, bool) {
	last := t.tokens[len(t.tokens)-1]
	if last.formula > 0 {
		if span.Type != "math" || span.Node == nil || mathFormulaID(doc, *span.Node) != last.formula {
			return 0, false
		}
		t.next()
		return 0, true
	}
	if (span.Type != "text" && span.Type != "reference" && span.Type != "note_reference") || span.Text == nil {
		return 0, false
	}
	cut, matched, done := matchSpanBackwards(*span.Text, last.runes[:t.size])
	if !matched {
		return 0, false
	}
	if !done {
		t.size -= len([]rune(compactNorm((*span.Text)[cut:])))
		return 0, true
	}
	t.next()
	return cut, cut == 0 || len(t.tokens) == 0
}

// next goes on to the token before the one that was found.
func (t *tokensLeft) next() {
	t.tokens = t.tokens[:len(t.tokens)-1]
	if len(t.tokens) > 0 {
		t.size = len(t.tokens[len(t.tokens)-1].runes)
	}
}

func finishGapAtBoundary(body []*paperdoc.Span, at int) ([]*paperdoc.Span, bool) {
	if at <= 0 || !hasNonBlankBefore(body, at) || hasVisualObstacleBefore(body, at) {
		return nil, false
	}
	return insertFillGapAt(body, at), true
}

func matchSpanBackwards(text string, want []rune) (cut int, ok, done bool) {
	pos, wi := len(text), len(want)
	for pos > 0 && wi > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:pos])
		if unicode.IsSpace(r) {
			pos -= size
			continue
		}
		normed := []rune(norm.NFKC.String(string(r)))
		if len(normed) == 0 || wi < len(normed) {
			return 0, false, false
		}
		for _, char := range slices.Backward(normed) {
			if char != want[wi-1] {
				return 0, false, false
			}
			wi--
		}
		pos -= size
	}
	if wi == 0 {
		if strings.TrimSpace(text[:pos]) == "" {
			return 0, true, true
		}
		return pos, true, true
	}
	return 0, strings.TrimSpace(text[:pos]) == "", false
}

func splitSpanAt(body []*paperdoc.Span, si, cut int) ([]*paperdoc.Span, bool) {
	span := body[si]
	if span.Type != "text" || span.Text == nil || !splittableTextSpan(span) {
		return nil, false
	}
	before := (*span.Text)[:cut]
	if last, _ := utf8.DecodeLastRuneInString(before); !unicode.IsSpace(last) {
		return nil, false
	}
	leftText, rightText := strings.TrimRightFunc(before, unicode.IsSpace), (*span.Text)[cut:]
	if leftText == "" && !hasNonBlankBefore(body, si) {
		return nil, false
	}
	out := make([]*paperdoc.Span, 0, len(body)+2)
	out = append(out, body[:si]...)
	if leftText != "" {
		out = append(out, copyTextSpan(span, leftText))
	}
	return append(append(out, fillGapSpan(), copyTextSpan(span, rightText)), body[si+1:]...), true
}

func splittableTextSpan(span *paperdoc.Span) bool {
	return span.ExternalLink == nil && span.Citation == nil && span.CitationLink == nil &&
		span.BibliographyEntry == nil && span.GlyphName == nil && len(span.Extra) == 0
}

func copyTextSpan(span *paperdoc.Span, text string) *paperdoc.Span {
	copied := *span
	copied.Text = &text
	return &copied
}

func fillGapSpan() *paperdoc.Span {
	gap := flushGapText
	return &paperdoc.Span{Type: "text", Text: &gap}
}

func insertFillGapAt(body []*paperdoc.Span, at int) []*paperdoc.Span {
	right := slices.Clone(body[at:])
	if len(right) > 0 && right[0].Type == "text" && right[0].Text != nil && splittableTextSpan(right[0]) {
		if trimmed := strings.TrimLeftFunc(*right[0].Text, unicode.IsSpace); trimmed != *right[0].Text && trimmed != "" {
			right[0] = copyTextSpan(right[0], trimmed)
		}
	}
	out := make([]*paperdoc.Span, 0, len(body)+1)
	prev := body[at-1]
	if prev.Type == "text" && prev.Style == nil && prev.Color == nil && !prev.LineBreak && prev.Text != nil && strings.TrimSpace(*prev.Text) == "" {
		return append(append(append(out, body[:at-1]...), fillGapSpan()), right...)
	}
	if prev.Type == "text" && prev.Text != nil && splittableTextSpan(prev) {
		if trimmed := strings.TrimRightFunc(*prev.Text, unicode.IsSpace); trimmed != *prev.Text && trimmed != "" {
			return append(append(append(out, body[:at-1]...), copyTextSpan(prev, trimmed), fillGapSpan()), right...)
		}
	}
	return append(append(append(out, body[:at]...), fillGapSpan()), right...)
}

func hasNonBlankBefore(body []*paperdoc.Span, at int) bool {
	return slices.ContainsFunc(body[:at], func(s *paperdoc.Span) bool { return !paperdoc.BlankSpan(s) })
}

func hasVisualObstacleBefore(body []*paperdoc.Span, at int) bool {
	for i := at - 1; i >= 0; i-- {
		if !paperdoc.BlankSpan(body[i]) {
			return body[i].Type == "image" || body[i].Type == "rule"
		}
	}
	return false
}

func mathFormulaID(doc *paperdoc.Document, nodeID string) int64 {
	if node := doc.Nodes[nodeID]; node != nil {
		if prov, ok := node.Extra["provenance"].(map[string]any); ok {
			id, _ := prov["formula"].(int64)
			return id
		}
	}
	return 0
}

func compactNorm(text string) string {
	var b strings.Builder
	for _, r := range norm.NFKC.String(text) {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func flushSkipNodes(doc *paperdoc.Document) map[string]bool {
	skip := map[string]bool{}
	if doc.Index != nil {
		for _, idx := range doc.Index.Indexes {
			for _, entry := range idx.Entries {
				for _, loc := range entry.Locators {
					skip[loc.Block] = true
				}
			}
		}
	}
	return skip
}
