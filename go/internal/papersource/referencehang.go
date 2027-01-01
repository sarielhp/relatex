package papersource

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// Hanging indents of unlabelled bibliographies (author-year styles such as natbib, apalike, ACL):
// read from the glyph map's typeset lines, decided per run from its single-column multi-line
// entries, and stored as HangMilliEm on every unlabelled entry in that run (at most 2.5em).
const (
	hangMinEm       = 0.25
	hangMaxCheckEm  = 4.0
	hangMaxMilliEm  = 2500
	hangTolMinPt    = 1.5
	hangTolEm       = 0.15
	hangClusterEm   = 0.15
	hangDefaultEmPt = 10.0
)

var (
	bibBracketLabel = regexp.MustCompile(`\A\s*\[[^\]]{1,80}\](\s+|\z)`)
	bibNumberLabel  = regexp.MustCompile(`\A\s*[0-9]{1,4}\.(\s+|\z)`)
)

type hangLine struct {
	page            int
	left, right, y  float64
	em              float64
	hasTextBaseline bool
	hasTextEm       bool
}

type bibRun struct {
	entries []string // unlabelled opening entry paragraph IDs
	total   int      // all opening entry paragraphs (labelled + unlabelled)
}

func (s *Source) markReferenceHang(doc *paperdoc.Document, index *ownerIndex, columns []reading.Extent) error {
	runs := unlabelledBibRuns(doc)
	if len(runs) == 0 {
		return nil
	}
	wanted := map[string]bool{}
	for _, run := range runs {
		for _, id := range run.entries {
			wanted[id] = true
		}
	}
	mathParent := bibliographyMathParents(doc, wanted)
	linesByNode := map[string][]hangLine{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		collectHangLines(page, index, mathParent, wanted, linesByNode)
		return true, nil
	})
	if err != nil {
		return err
	}
	for _, run := range runs {
		hang := listHangMilliEm(run.entries, linesByNode, columns)
		if hang <= 0 {
			continue
		}
		for _, id := range run.entries {
			if node := doc.Nodes[id]; node != nil {
				value := hang
				node.HangMilliEm = &value
			}
		}
	}
	return nil
}

func bibliographyMathParents(doc *paperdoc.Document, wanted map[string]bool) map[string]string {
	parents := map[string]string{}
	for id := range wanted {
		if node := doc.Nodes[id]; node != nil {
			for _, child := range node.Children {
				parents[child] = id
			}
		}
	}
	return parents
}

func unlabelledBibRuns(doc *paperdoc.Document) []bibRun {
	if doc == nil {
		return nil
	}
	parentIDs := make([]string, 0, len(doc.Nodes))
	for id, node := range doc.Nodes {
		if node != nil && len(node.Children) > 0 {
			parentIDs = append(parentIDs, id)
		}
	}
	slices.Sort(parentIDs)
	var runs []bibRun
	for _, pid := range parentIDs {
		runs = append(runs, collectParentBibRuns(doc, doc.Nodes[pid])...)
	}
	return runs
}

func collectParentBibRuns(doc *paperdoc.Document, parent *paperdoc.Node) []bibRun {
	var runs []bibRun
	var cur bibRun
	var lastEntry int64
	flush := func() {
		labelled := cur.total - len(cur.entries)
		if cur.total >= 2 && len(cur.entries) >= 2 && labelled*2 < cur.total {
			runs = append(runs, cur)
		}
		cur, lastEntry = bibRun{}, 0
	}
	for _, childID := range parent.Children {
		child := doc.Nodes[childID]
		entry := bibEntryNum(child)
		if entry == 0 {
			if !continuesBibDisplay(child, lastEntry) {
				flush()
			}
			continue
		}
		if entry == lastEntry {
			continue
		}
		lastEntry = entry
		cur.total++
		if !hasBibLabel(child) {
			cur.entries = append(cur.entries, childID)
		}
	}
	flush()
	return runs
}

func bibEntryNum(node *paperdoc.Node) int64 {
	if node == nil || node.Type != "paragraph" || len(node.Content) == 0 ||
		node.Content[0] == nil || node.Content[0].Type != "text" || holdsTable(node) {
		return 0
	}
	if node.Content[0].BibliographyEntry == nil || *node.Content[0].BibliographyEntry <= 0 {
		return 0
	}
	return *node.Content[0].BibliographyEntry
}

func continuesBibDisplay(node *paperdoc.Node, lastEntry int64) bool {
	if lastEntry <= 0 || node == nil || node.Type != "display_math" || len(node.Content) == 0 || node.Content[0] == nil {
		return false
	}
	return node.Content[0].BibliographyEntry != nil && *node.Content[0].BibliographyEntry == lastEntry
}

func hasBibLabel(node *paperdoc.Node) bool {
	if node == nil || len(node.Content) == 0 || node.Content[0] == nil || node.Content[0].Type != "text" || node.Content[0].Text == nil {
		return false
	}
	first := *node.Content[0].Text
	if bibBracketLabel.MatchString(first) || bibNumberLabel.MatchString(first) {
		return true
	}
	return hasMultiSpanBracketLabel(node.Content)
}

func hasMultiSpanBracketLabel(spans []*paperdoc.Span) bool {
	if len(spans) < 2 || !strings.HasPrefix(strings.TrimLeftFunc(*spans[0].Text, unicode.IsSpace), "[") {
		return false
	}
	for i := 1; i < min(len(spans), 5); i++ {
		sp := spans[i]
		if sp == nil || sp.Type != "text" || sp.Text == nil {
			continue
		}
		trimmed := strings.TrimSpace(*sp.Text)
		if !strings.HasSuffix(trimmed, "]") {
			continue
		}
		if i+1 == len(spans) || spanStartsWithSpace(spans[i+1]) || strings.TrimRightFunc(*sp.Text, unicode.IsSpace) != *sp.Text {
			return true
		}
	}
	return false
}

func spanStartsWithSpace(span *paperdoc.Span) bool {
	if span == nil || span.Type != "text" || span.Text == nil || *span.Text == "" {
		return false
	}
	return unicode.IsSpace(rune((*span.Text)[0]))
}

type hangLineReader struct {
	index      *ownerIndex
	mathParent map[string]string
	wanted     map[string]bool
	out        map[string][]hangLine
	cur        hangLine
	node       string
	formula    string
	started    bool
}

func collectHangLines(page glyphMapPage, index *ownerIndex, mathParent map[string]string, wanted map[string]bool, out map[string][]hangLine) {
	if !wholeGlyphs(page) || len(page.Glyphs.Formula) != len(page.Glyphs.Text) {
		return
	}
	reader := hangLineReader{index: index, mathParent: mathParent, wanted: wanted, out: out}
	var x, y int64
	g := page.Glyphs
	for at := range len(g.Text) {
		x, y = x+g.DX[at], y+g.DY[at]
		if reader.drawable(page, at) {
			reader.glyph(page, at, x, y)
		}
		if g.Flags[at]&lineEnd != 0 && !insideFormula(page, at) {
			reader.flush(page.Page)
		}
	}
	reader.flush(page.Page)
}

func (r *hangLineReader) drawable(page glyphMapPage, at int) bool {
	g := page.Glyphs
	if g.Flags[at]&unknownPosition != 0 || page.Matrices[strconv.Itoa(at+1)] != nil {
		return false
	}
	return at >= len(g.Picture) || g.Picture[at] == 0
}

func (r *hangLineReader) glyph(page glyphMapPage, at int, x, y int64) {
	g := page.Glyphs
	metric := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
	if len(metric) == 0 {
		return
	}
	left, right, base := bigPoints(x), bigPoints(x+metric[0]), bigPoints(y)
	if !r.started {
		r.cur = hangLine{left: left, right: right, y: base}
		r.started = true
	} else {
		r.cur.left = min(r.cur.left, left)
		r.cur.right = max(r.cur.right, right)
	}
	r.updateMetrics(page, at, base)
	if r.node == "" && g.Formula[at] == 0 {
		r.node = r.index.owner(page.Page, 0, g.Owner[at], g.Slot[at], g.Text[at])
	}
	if r.formula == "" && g.Formula[at] > 0 {
		r.formula = r.mathParent[r.index.formulaNodes[g.Formula[at]]]
	}
}

func (r *hangLineReader) updateMetrics(page glyphMapPage, at int, base float64) {
	g := page.Glyphs
	if !r.cur.hasTextBaseline && g.Formula[at] == 0 {
		r.cur.y = base
		r.cur.hasTextBaseline = true
	}
	font, ok := page.Fonts[strconv.Itoa(int(g.Font[at]))]
	if !ok || font.Size <= 0 {
		return
	}
	em := bigPoints(font.Size)
	if r.cur.em == 0 {
		r.cur.em = em
	}
	if !r.cur.hasTextEm && g.Formula[at] == 0 {
		r.cur.em = em
		r.cur.hasTextEm = true
	}
}

func (r *hangLineReader) flush(page int) {
	id := r.node
	if id == "" {
		id = r.formula
	}
	id, _ = strings.CutSuffix(id, reading.TitleSuffix)
	if r.started && r.wanted[id] {
		r.cur.page = page
		r.out[id] = append(r.out[id], r.cur)
	}
	r.cur, r.node, r.formula, r.started = hangLine{}, "", "", false
}

func listHangMilliEm(entries []string, linesByNode map[string][]hangLine, columns []reading.Extent) int64 {
	candidates := 0
	var hangs []float64
	for _, id := range entries {
		em, ok := entryHangEm(linesByNode[id], columns)
		if !ok {
			continue
		}
		candidates++
		if em > 0 {
			hangs = append(hangs, em)
		}
	}
	if candidates == 0 || len(hangs)*2 <= candidates {
		return 0
	}
	slices.Sort(hangs)
	bestStart, bestCount := largestHangCluster(hangs)
	if bestCount*2 <= candidates {
		return 0
	}
	med := medianFloat(hangs[bestStart : bestStart+bestCount])
	milli := int64(math.Round(med * 1000))
	if milli <= 0 {
		return 0
	}
	return min(milli, hangMaxMilliEm)
}

func largestHangCluster(sorted []float64) (start, count int) {
	left := 0
	for right := range sorted {
		for sorted[right]-sorted[left] > hangClusterEm {
			left++
		}
		if size := right - left + 1; size > count {
			start, count = left, size
		}
	}
	return start, count
}

func entryHangEm(lines []hangLine, columns []reading.Extent) (float64, bool) {
	if len(lines) < 2 {
		return 0, false
	}
	first := lines[0]
	for i := 1; i < len(lines); i++ {
		if !sameColumnLine(first, lines[i-1], lines[i], columns) {
			return 0, false
		}
	}
	em := medianEm(lines)
	diffs := make([]float64, 0, len(lines)-1)
	for i := 1; i < len(lines); i++ {
		diffs = append(diffs, lines[i].left-first.left)
	}
	tol := max(hangTolMinPt, hangTolEm*em)
	if slices.Max(diffs)-slices.Min(diffs) > tol {
		return 0, true
	}
	med := medianFloat(diffs)
	if med < hangMinEm*em || med > hangMaxCheckEm*em {
		return 0, true
	}
	return med / em, true
}

func sameColumnLine(first, prev, cur hangLine, columns []reading.Extent) bool {
	if cur.page != first.page || cur.y <= prev.y || cur.left >= first.right {
		return false
	}
	if len(columns) <= 1 {
		return true
	}
	firstCol := reading.Tightest([]reading.Extent{{Left: first.left, Right: first.right}}, columns)
	curCol := reading.Tightest([]reading.Extent{{Left: cur.left, Right: cur.right}}, columns)
	if first.right > firstCol.Right+4 || cur.right > curCol.Right+4 {
		return true
	}
	return firstCol.Left <= curCol.Right && curCol.Left <= firstCol.Right
}

func medianEm(lines []hangLine) float64 {
	ems := make([]float64, 0, len(lines))
	for _, line := range lines {
		if line.em > 0 {
			ems = append(ems, line.em)
		}
	}
	if len(ems) == 0 {
		return hangDefaultEmPt
	}
	slices.Sort(ems)
	return medianFloat(ems)
}

func medianFloat(values []float64) float64 {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}
