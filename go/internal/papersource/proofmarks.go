package papersource

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

const wordBoundary = 1

func isFilledRuleQED(item OwnerFlowItem) bool {
	if item.Type != "symbol" || item.Text != "" || item.Box == nil || item.Box.Rules != 1 || item.Box.Width <= 0 {
		return false
	}
	height := item.Box.Height + item.Box.Depth
	return height > 0 && min(item.Box.Width, height)*2 >= max(item.Box.Width, height)
}

func addQEDFilled(filled map[slotRef]bool, qedNames map[int64]bool, record OwnerStreamRecord) {
	if record.Owner <= 0 || len(qedNames) == 0 {
		return
	}
	for idx, item := range record.Items {
		if item.Type == "symbol" && item.HasSymbol && qedNames[item.Symbol] && isFilledRuleQED(item) {
			filled[slotRef{Owner: record.Owner, Slot: int64(idx + 1)}] = true
		}
	}
}

func (s *Source) recordQEDMarks(document *paperdoc.Document) {
	if document == nil || len(s.ownerHints.qedFilled) == 0 {
		return
	}
	parents := map[string]string{}
	for id, node := range document.Nodes {
		for _, child := range node.Children {
			parents[child] = id
		}
	}
	for id, node := range document.Nodes {
		if !hasDrawnQED(node) || !flowHasFilledQED(node, s.ownerHints.qedFilled) {
			continue
		}
		holder := enclosingProofOrTheorem(id, parents, document)
		if holder == nil {
			continue
		}
		if holder.Semantics == nil {
			kind := holder.Type
			holder.Semantics = &paperdoc.Semantics{Kind: &kind}
		}
		if holder.Semantics.Extra == nil {
			holder.Semantics.Extra = map[string]any{}
		}
		holder.Semantics.Extra["qed_filled"] = true
	}
}

func hasDrawnQED(node *paperdoc.Node) bool {
	if node == nil || node.Type != "paragraph" {
		return false
	}
	return slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool {
		return span != nil && span.Type == "symbol" && span.Name != nil && *span.Name == "qed" &&
			span.Text == nil && span.Image == nil
	})
}

func flowHasFilledQED(node *paperdoc.Node, filled map[slotRef]bool) bool {
	prov, _ := node.Extra["provenance"].(map[string]any)
	flows, _ := prov["flow"].([]any)
	for _, raw := range flows {
		tuple, ok := raw.([]any)
		if !ok || len(tuple) != 3 {
			continue
		}
		owner, okO := tuple[0].(int64)
		first, okF := tuple[1].(int64)
		last, okL := tuple[2].(int64)
		if !okO || !okF || !okL {
			continue
		}
		for slot := first; slot <= last; slot++ {
			if filled[slotRef{Owner: owner, Slot: slot}] {
				return true
			}
		}
	}
	return false
}

func enclosingProofOrTheorem(id string, parents map[string]string, document *paperdoc.Document) *paperdoc.Node {
	for cur := parents[id]; cur != ""; cur = parents[cur] {
		if node := document.Nodes[cur]; node != nil && (node.Type == "proof" || node.Type == "theorem") {
			return node
		}
	}
	return nil
}

type headingTarget struct {
	block                                    *paperdoc.Node
	headFold                                 string
	headStarted, headDone                    bool
	headPage, nextPage                       int
	headY, headSize, nextY                   int64
	headLeft, headRight, nextLeft, nextRight float64
	nextStarted, nextDone                    bool
	headBuf                                  strings.Builder
}

type headingBreakReader struct {
	index   *ownerIndex
	targets map[string]*headingTarget
	order   []string
	blocks  map[string]string
}

func newHeadingBreakReader(document *paperdoc.Document, index *ownerIndex) *headingBreakReader {
	r := &headingBreakReader{index: index, targets: map[string]*headingTarget{}, blocks: map[string]string{}}
	for id, node := range document.Nodes {
		if node == nil {
			continue
		}
		if node.Type == "paragraph" {
			for _, child := range node.Children {
				r.blocks[child] = id
			}
		}
		if node.Type != "proof" && node.Type != "theorem" {
			continue
		}
		firstID := firstParagraphID(node, document)
		first := document.Nodes[firstID]
		folded := nonSpaceText(headingTextFor(node, first))
		if first == nil || folded == "" || r.targets[firstID] != nil {
			continue
		}
		r.targets[firstID] = &headingTarget{block: first, headFold: folded}
		r.order = append(r.order, firstID)
	}
	return r
}

func firstParagraphID(node *paperdoc.Node, document *paperdoc.Document) string {
	for _, childID := range node.Children {
		child := document.Nodes[childID]
		if child == nil {
			continue
		}
		if child.Type == "paragraph" {
			return childID
		}
		if found := firstParagraphID(child, document); found != "" {
			return found
		}
	}
	return ""
}

func headingTextFor(container, first *paperdoc.Node) string {
	if container.Semantics != nil && container.Semantics.PrintedHead != nil {
		if trimmed := strings.TrimSpace(*container.Semantics.PrintedHead); trimmed != "" {
			return trimmed
		}
	}
	if container.Type != "proof" || first == nil || len(first.Content) == 0 {
		return ""
	}
	span := first.Content[0]
	if span == nil || span.Type != "text" || span.Text == nil || span.Style == nil {
		return ""
	}
	if text := strings.TrimSpace(*span.Text); strings.HasSuffix(text, ".") || strings.HasSuffix(text, ":") {
		return text
	}
	return ""
}

func (r *headingBreakReader) page(page glyphMapPage) {
	if len(r.targets) == 0 || !wholeGlyphs(page) || len(page.Glyphs.Formula) != len(page.Glyphs.Text) {
		return
	}
	g := page.Glyphs
	var x, y int64
	for at := range g.Text {
		x += g.DX[at]
		y += g.DY[at]
		if _, moved := page.Matrices[strconv.Itoa(at+1)]; !moved && g.Flags[at]&unknownPosition == 0 {
			r.glyph(page, at, x, y)
		}
		if at < len(g.EX) {
			x += g.EX[at]
		}
	}
}

func (r *headingBreakReader) glyph(page glyphMapPage, at int, x, y int64) {
	g := page.Glyphs
	owner, _ := strings.CutSuffix(r.index.owner(page.Page, g.Formula[at], g.Owner[at], g.Slot[at], g.Text[at]), reading.TitleSuffix)
	if block := r.blocks[owner]; block != "" {
		owner = block
	}
	target := r.targets[owner]
	metric := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
	if target == nil || target.nextDone || len(metric) == 0 {
		return
	}
	left, right := bigPoints(x), bigPoints(x+metric[0])
	if !target.headDone {
		r.headGlyph(target, page, at, y, left, right)
		return
	}
	r.nextGlyph(target, page.Page, g.Text[at], g.Flags[at], y, left, right)
}

func (r *headingBreakReader) headGlyph(target *headingTarget, page glyphMapPage, at int, y int64, left, right float64) {
	g := page.Glyphs
	if text := nonSpaceText(g.Text[at]); text != "" {
		if !target.headStarted {
			target.headLeft, target.headRight, target.headStarted = left, right, true
		} else {
			target.headLeft, target.headRight = min(target.headLeft, left), max(target.headRight, right)
		}
		target.headPage, target.headY = page.Page, y
		target.headSize = page.Fonts[strconv.FormatInt(g.Font[at], 10)].Size
		target.headBuf.WriteString(text)
	}
	if target.headStarted && g.Flags[at]&lineEnd != 0 {
		target.headDone = true
	}
}

func (r *headingBreakReader) nextGlyph(target *headingTarget, page int, raw string, flags, y int64, left, right float64) {
	if !target.nextStarted && nonSpaceText(raw) == "" {
		return
	}
	if !target.nextStarted {
		target.nextStarted, target.nextPage, target.nextY = true, page, y
		target.nextLeft, target.nextRight = left, right
	} else {
		target.nextLeft, target.nextRight = min(target.nextLeft, left), max(target.nextRight, right)
	}
	if flags&(wordBoundary|lineEnd) != 0 {
		target.nextDone = true
	}
}

func (r *headingBreakReader) apply(columns []reading.Extent) {
	for _, id := range r.order {
		if target := r.targets[id]; shouldBreakAfterHeading(target, columns) {
			insertHeadingBreak(target.block, target.headFold)
		}
	}
}

func shouldBreakAfterHeading(target *headingTarget, columns []reading.Extent) bool {
	if !target.headDone || !target.nextStarted || target.headBuf.String() != target.headFold ||
		target.nextPage != target.headPage || target.nextY <= target.headY || target.nextRight < target.nextLeft {
		return false
	}
	space := bigPoints(target.headSize / 4)
	for _, col := range columns {
		if target.headLeft >= col.Left-1 && target.headRight <= col.Right+1 {
			return target.headRight+space+(target.nextRight-target.nextLeft) <= col.Right+1
		}
	}
	return false
}

func nonSpaceText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func insertHeadingBreak(node *paperdoc.Node, headFold string) bool {
	need := utf8.RuneCountInString(headFold)
	for idx, span := range node.Content {
		if span == nil {
			continue
		}
		if span.LineBreak {
			return false
		}
		if span.Type != "text" || span.Text == nil {
			continue
		}
		cut := byteOffsetAfterRunes(*span.Text, need)
		if cut < 0 {
			need -= utf8.RuneCountInString(nonSpaceText(*span.Text))
			continue
		}
		return applyBreakAt(node, idx, cut)
	}
	return false
}

func byteOffsetAfterRunes(s string, need int) int {
	for i, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		if need--; need <= 0 {
			return i + utf8.RuneLen(r)
		}
	}
	return -1
}

func applyBreakAt(node *paperdoc.Node, idx, cut int) bool {
	span := node.Content[idx]
	after := (*span.Text)[cut:]
	if strings.TrimSpace(after) == "" {
		return insertBreakAfterSpan(node, idx)
	}
	if span.ExternalLink != nil || span.Citation != nil || span.CitationLink != nil ||
		span.BibliographyEntry != nil || span.GlyphName != nil {
		return false
	}
	left, right := *span, *span
	before, rest := strings.TrimRightFunc((*span.Text)[:cut], unicode.IsSpace), strings.TrimLeftFunc(after, unicode.IsSpace)
	left.Text, right.Text = &before, &rest
	if span.Extra != nil {
		left.Extra, right.Extra = maps.Clone(span.Extra), maps.Clone(span.Extra)
	}
	brk := &paperdoc.Span{Type: "text", Text: new(" "), LineBreak: true}
	node.Content = slices.Concat(node.Content[:idx], []*paperdoc.Span{&left, brk, &right}, node.Content[idx+1:])
	return true
}

func insertBreakAfterSpan(node *paperdoc.Node, idx int) bool {
	span := node.Content[idx]
	trimmed := strings.TrimRightFunc(*span.Text, unicode.IsSpace)
	span.Text = &trimmed
	nextIdx := idx + 1
	if nextIdx >= len(node.Content) || (node.Content[nextIdx] != nil && node.Content[nextIdx].LineBreak) {
		return false
	}
	brk := &paperdoc.Span{Type: "text", Text: new(" "), LineBreak: true}
	next := node.Content[nextIdx]
	if next != nil && next.Type == "text" && next.Text != nil &&
		next.ExternalLink == nil && next.Citation == nil && next.CitationLink == nil {
		rest := strings.TrimLeftFunc(*next.Text, unicode.IsSpace)
		if rest == "" {
			node.Content[nextIdx] = brk
			return true
		}
		next.Text = &rest
	}
	node.Content = slices.Concat(node.Content[:nextIdx], []*paperdoc.Span{brk}, node.Content[nextIdx:])
	return true
}
