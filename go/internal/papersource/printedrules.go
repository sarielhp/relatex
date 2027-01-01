package papersource

import (
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// Printed horizontal dividing rules: thin standalone horizontal rules painted in the ordinary PDF
// in the vertical space between two consecutive blocks of running text, front matter, headings or
// references in the same column become rule_after on the preceding block.

const (
	bpToPt             = 72.27 / 72.0
	printedRuleMaxPt   = 1.5
	printedRuleMinW    = 40.0
	printedRuleNearPt  = 3.0
	printedRuleLineTol = 4.0
	printedRuleColTol  = 3.0
	printedRuleFull    = 0.985
	printedRuleAlign   = 3.0
	printedRuleRepY    = 1.0
	printedRuleRepW    = 2.0
	// shortRule is the largest share of its column that a rule between two blocks at the top of the column takes.
	shortRule = 0.5
	// mostIndent is the widest indent of a paragraph, in bp.
	mostIndent = 30.0
)

var (
	allowedRuleAncestors = map[string]bool{"document": true, "section": true}
	excludedTreeTypes    = map[string]bool{
		"table": true, "row": true, "cell": true, "float": true, "caption": true,
		"picture": true, "note": true, "furniture": true, "display": true,
		"framed": true, "code": true, "listing": true,
	}
)

type placedGlyph struct {
	box      [4]float64
	block    string
	excluded bool
	// furniture: the glyph is one of a running head or foot or a page number.
	furniture bool
}

type rulePageData struct {
	page    int64
	glyphs  []placedGlyph
	figures [][4]float64
	hull    reading.Extent
	hasHull bool
}

type ruleDocInfo struct {
	doc        *paperdoc.Document
	mainIndex  map[string]int
	eligible   map[string]bool
	mathParent map[string]string
	parents    map[string]string
	entities   map[int64]*printtree.Entity
	columns    []reading.Extent
	geoWidthBP float64
}

// markPrintedRules attaches rule_after to main-flow blocks followed by a standalone printed rule.
func (s *Source) markPrintedRules(document *paperdoc.Document, pageRules map[int64][]pdfpaint.HorizontalRule) error {
	if len(pageRules) == 0 || document == nil || len(document.MainBlockOrder) < 2 || s.slotBlocks == nil {
		return nil
	}
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	entities, err := s.printTree()
	if err != nil {
		return err
	}
	index := newOwnerIndex(document, s.retention, s.slotBlocks, s.leads)
	index.flowBlocks = s.flowBlocks
	index.decorations = s.ownerHints.decorations
	index.qedAliases = s.ownerHints.qedAliases
	index.noteCalls = s.ownerHints.noteCalls
	var pages []glyphMapPage
	_, err = s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		pages = append(pages, page)
		return true, nil
	})
	if err != nil {
		return err
	}
	applyPrintedRules(document, pages, pageRules, index, entities)
	return nil
}

func applyPrintedRules(doc *paperdoc.Document, pages []glyphMapPage, pageRules map[int64][]pdfpaint.HorizontalRule,
	index *ownerIndex, entities []printtree.Entity) {
	info := buildRuleDocInfo(doc, pages, index, entities)
	for _, page := range pages {
		rules := pageRules[int64(page.Page)]
		if len(rules) == 0 {
			continue
		}
		data := readRulePage(page, index, info)
		for _, rule := range rules {
			if !repeatsOnOtherPage(int64(page.Page), rule, pageRules) || data.amongText(rule) {
				info.matchRule(data, rule)
			}
		}
	}
}

// amongText is whether text is printed above a rule and below it: one at the same height on two pages is then no line of their heads or feet.
func (data *rulePageData) amongText(rule pdfpaint.HorizontalRule) bool {
	printed := func(there func(box [4]float64) bool) bool {
		return slices.ContainsFunc(data.glyphs, func(glyph placedGlyph) bool {
			return !glyph.excluded && glyph.box[0] < rule.Right && glyph.box[2] > rule.Left && there(glyph.box)
		})
	}
	return printed(func(box [4]float64) bool { return box[3] <= rule.Top }) && printed(func(box [4]float64) bool { return box[1] >= rule.Bottom })
}

func repeatsOnOtherPage(page int64, rule pdfpaint.HorizontalRule, all map[int64][]pdfpaint.HorizontalRule) bool {
	w := rule.Right - rule.Left
	for other, rules := range all {
		if other == page {
			continue
		}
		for _, r := range rules {
			if math.Abs(r.Top-rule.Top) <= printedRuleRepY && math.Abs((r.Right-r.Left)-w) <= printedRuleRepW {
				return true
			}
		}
	}
	return false
}

func buildRuleDocInfo(doc *paperdoc.Document, pages []glyphMapPage, index *ownerIndex, entities []printtree.Entity) *ruleDocInfo {
	parent := map[string]string{}
	for pid, node := range doc.Nodes {
		if node == nil {
			continue
		}
		for _, cid := range node.Children {
			parent[cid] = pid
		}
	}
	mainIndex := make(map[string]int, len(doc.MainBlockOrder))
	for i, id := range doc.MainBlockOrder {
		mainIndex[id] = i
	}
	eligible := map[string]bool{}
	mathParent := map[string]string{}
	for id, node := range doc.Nodes {
		if node == nil {
			continue
		}
		if node.Type == "math" {
			mathParent[id] = parent[id]
		}
		if isEligibleRuleBlock(doc, parent, mainIndex, id, node) {
			eligible[id] = true
		}
	}
	entMap := make(map[int64]*printtree.Entity, len(entities))
	for i := range entities {
		entMap[entities[i].ID] = &entities[i]
	}
	reader := &lineReader{index: index, lines: map[string][]reading.Extent{}, skips: map[string][]int{}}
	for _, page := range pages {
		reader.page(page)
	}
	paragraphs := make([][]reading.Extent, 0, len(reader.order))
	for _, id := range reader.order {
		if node := doc.Nodes[id]; node != nil && node.Type == "paragraph" {
			paragraphs = append(paragraphs, reader.lines[id])
		}
	}
	return &ruleDocInfo{
		doc: doc, mainIndex: mainIndex, eligible: eligible, mathParent: mathParent, parents: parent,
		entities: entMap, columns: reading.TextColumns(paragraphs), geoWidthBP: docColumnWidthBP(doc),
	}
}

func isEligibleRuleBlock(doc *paperdoc.Document, parent map[string]string, mainIndex map[string]int, id string, node *paperdoc.Node) bool {
	if _, inMain := mainIndex[id]; !inMain {
		return false
	}
	if (node.Type != "paragraph" && node.Type != "heading") || len(node.ProgramLines) > 0 {
		return false
	}
	if !hasRunningContent(node) {
		return false
	}
	for cur := parent[id]; cur != ""; cur = parent[cur] {
		anc := doc.Nodes[cur]
		if anc == nil || !allowedRuleAncestors[anc.Type] {
			return false
		}
	}
	return true
}

func hasRunningContent(node *paperdoc.Node) bool {
	return slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool {
		if span == nil {
			return false
		}
		switch span.Type {
		case "text":
			return span.Text != nil && strings.TrimSpace(*span.Text) != ""
		case "math", "reference", "note_reference", "symbol":
			return true
		}
		return false
	})
}

func docColumnWidthBP(doc *paperdoc.Document) float64 {
	if doc == nil || doc.PageGeometry == nil {
		return 0
	}
	g := doc.PageGeometry
	if g.TextWidthSP != nil && *g.TextWidthSP > 0 {
		return bigPoints(*g.TextWidthSP)
	}
	if g.ColumnWidthSP != nil && *g.ColumnWidthSP > 0 {
		return bigPoints(*g.ColumnWidthSP)
	}
	return 0
}

func (info *ruleDocInfo) excludedEntity(id int64) bool {
	for cur := id; cur > 0; {
		ent := info.entities[cur]
		if ent == nil {
			return false
		}
		if excludedTreeTypes[ent.Type] {
			return true
		}
		cur = ent.Parent
	}
	return false
}

func (info *ruleDocInfo) isFurniture(id int64) bool {
	entity := info.entities[id]
	return entity != nil && entity.Type == "furniture"
}

func readRulePage(page glyphMapPage, index *ownerIndex, info *ruleDocInfo) rulePageData {
	data := rulePageData{page: int64(page.Page)}
	for _, box := range page.Images {
		if len(box) >= 4 {
			data.figures = append(data.figures, [4]float64{bigPoints(box[0]), bigPoints(box[1]), bigPoints(box[2]), bigPoints(box[3])})
		}
	}
	for _, box := range page.Pictures {
		if len(box) >= 4 {
			data.figures = append(data.figures, [4]float64{bigPoints(box[0]), bigPoints(box[1]), bigPoints(box[2]), bigPoints(box[3])})
		}
	}
	g := page.Glyphs
	size := len(g.Text)
	if !wholeGlyphs(page) || len(g.Formula) != size {
		return data
	}
	pictures, boxes := pictureColumn(page), boxColumn(page)
	data.glyphs = make([]placedGlyph, 0, size)
	var x, y int64
	for at := range size {
		x, y = x+g.DX[at], y+g.DY[at]
		if g.Flags[at]&unknownPosition != 0 {
			continue
		}
		box := glyphBox(page, at, x, y)
		pg := classifyGlyph(page, at, box, pictures, boxes, index, info, data.glyphs)
		data.glyphs = append(data.glyphs, pg)
		if !pg.excluded {
			updateHull(&data, box)
		}
	}
	return data
}

func classifyGlyph(page glyphMapPage, at int, box [4]float64, pictures glyphPictureColumn, boxes []int64,
	index *ownerIndex, info *ruleDocInfo, prev []placedGlyph) placedGlyph {
	g := page.Glyphs
	if pictures[at] > 0 || info.excludedEntity(boxes[at]) {
		return placedGlyph{box: box, excluded: true, furniture: pictures[at] == 0 && info.isFurniture(boxes[at])}
	}
	if len(prev) > 0 && g.Owner[at] == 0 && g.Formula[at] == 0 && g.Flags[at]&brokenLineHyphen != 0 {
		last := prev[len(prev)-1]
		return placedGlyph{box: box, block: last.block, excluded: last.excluded}
	}
	owner := index.owner(page.Page, g.Formula[at], g.Owner[at], g.Slot[at], g.Text[at])
	owner, _ = strings.CutSuffix(owner, reading.TitleSuffix)
	if host, isMath := info.mathParent[owner]; isMath {
		owner = host
	}
	if owner == "" || !info.eligible[owner] {
		return placedGlyph{box: box, block: owner, excluded: true}
	}
	return placedGlyph{box: box, block: owner}
}

func updateHull(data *rulePageData, box [4]float64) {
	if !data.hasHull {
		data.hull = reading.Extent{Left: box[0], Right: box[2]}
		data.hasHull = true
		return
	}
	data.hull.Left = min(data.hull.Left, box[0])
	data.hull.Right = max(data.hull.Right, box[2])
}

func (info *ruleDocInfo) matchRule(data rulePageData, r pdfpaint.HorizontalRule) {
	thicknessPt := (r.Bottom - r.Top) * bpToPt
	widthPt := (r.Right - r.Left) * bpToPt
	if thicknessPt <= 0 || thicknessPt > printedRuleMaxPt || widthPt < printedRuleMinW {
		return
	}
	if overlapsFigure(r, data.figures) {
		return
	}
	col, ok := info.ruleColumn(r, data)
	if !ok || col.Right-col.Left < printedRuleMinW/bpToPt {
		return
	}
	if glyphBlocksRule(r, col, data.glyphs) {
		return
	}
	belowID, okBelow := info.belowBlock(data, col, r.Bottom)
	aboveID, okAbove := adjacentBlock(data, col, r.Top, true)
	if !okAbove && okBelow {
		col = info.withIndent(data.glyphs, col, belowID)
		aboveID, okAbove = info.blockBeforeColumn(data, col, r, belowID)
	}
	if !okBelow || !okAbove {
		return
	}
	before, holderID := info.blockBefore(belowID)
	if before != aboveID {
		return
	}
	if blockCrossesRule(data.glyphs, col, aboveID, r.Bottom, false) || blockCrossesRule(data.glyphs, col, belowID, r.Top, true) {
		return
	}
	above, below, holder := info.doc.Nodes[aboveID], info.doc.Nodes[belowID], info.doc.Nodes[holderID]
	if above == nil || below == nil || holder.RuleAfter != nil || hasEdgeWideRule(above, true) || hasEdgeWideRule(below, false) {
		return
	}
	holder.RuleAfter = makeRuleAfter(r, info.withoutIndent(col), thicknessPt)
}

// blockBefore is the block of text before a block, and the node behind which a rule between the two stands: the last of the floats that the
// document has there, which are printed elsewhere (papers/0085, the rule before the references), or the block itself.
func (info *ruleDocInfo) blockBefore(id string) (before, holder string) {
	for at := info.mainIndex[id] - 1; at >= 0; at-- {
		block := info.doc.MainBlockOrder[at]
		float := info.floatOf(block)
		if holder == "" {
			holder = float
		}
		if float == "" {
			if holder == "" {
				holder = block
			}
			return block, holder
		}
	}
	return "", ""
}

// floatOf is the figure or table a block is part of, or "".
func (info *ruleDocInfo) floatOf(id string) string {
	for ; id != ""; id = info.parents[id] {
		if isMovableFloat(info.doc.Nodes[id]) {
			return id
		}
	}
	return ""
}

// blockBeforeColumn is the block before the one below a rule at the top of its column or page: the text before the rule ends where another
// column or page does (the rule before the references, papers4/1074). Only a short rule in the middle is one between two blocks there: a
// long one belongs to the page's head, and one at the left to its notes.
func (info *ruleDocInfo) blockBeforeColumn(data rulePageData, col reading.Extent, r pdfpaint.HorizontalRule, belowID string) (string, bool) {
	if r.Right-r.Left > shortRule*(col.Right-col.Left) || math.Abs((r.Left-col.Left)-(col.Right-r.Right)) > printedRuleAlign {
		return "", false
	}
	before, _ := info.blockBefore(belowID)
	taken := slices.ContainsFunc(data.glyphs, func(g placedGlyph) bool {
		return inExtent(g.box, col) && !g.furniture && (g.box[3] <= r.Top || g.block == before)
	}) || slices.ContainsFunc(data.figures, func(f [4]float64) bool { return inExtent(f, col) && f[3] <= r.Top })
	return before, info.eligible[before] && !taken
}

// withoutIndent is the whole column of one that was read from the first lines of indented paragraphs: it ends at the same edge and begins an
// indent before.
func (info *ruleDocInfo) withoutIndent(col reading.Extent) reading.Extent {
	whole := col
	for _, other := range info.columns {
		if math.Abs(other.Right-col.Right) <= printedRuleColTol && other.Left < whole.Left && other.Left >= col.Left-mostIndent {
			whole.Left = other.Left
		}
	}
	return whole
}

// withIndent is a column that was read from the indent of its paragraphs on, or from a short label on, from where the lines of the block and
// those after it on the page begin.
func (info *ruleDocInfo) withIndent(glyphs []placedGlyph, col reading.Extent, block string) reading.Extent {
	left := col.Left
	for _, g := range glyphs {
		if !g.excluded && info.mainIndex[g.block] >= info.mainIndex[block] && g.box[0] >= col.Left-mostIndent {
			left = min(left, g.box[0])
		}
	}
	return reading.Extent{Left: left, Right: col.Right}
}

func overlapsFigure(r pdfpaint.HorizontalRule, figures [][4]float64) bool {
	return slices.ContainsFunc(figures, func(f [4]float64) bool {
		return r.Right >= f[0]-2 && r.Left <= f[2]+2 && r.Bottom >= f[1]-2 && r.Top <= f[3]+2
	})
}

func (info *ruleDocInfo) ruleColumn(r pdfpaint.HorizontalRule, data rulePageData) (reading.Extent, bool) {
	best := reading.Extent{}
	found := false
	for _, col := range info.columns {
		if r.Left >= col.Left-printedRuleColTol && r.Right <= col.Right+printedRuleColTol {
			if !found || col.Right-col.Left < best.Right-best.Left {
				best, found = col, true
			}
		}
	}
	if found {
		return best, true
	}
	if !data.hasHull {
		return reading.Extent{}, false
	}
	if r.Left >= data.hull.Left-printedRuleColTol && r.Right <= data.hull.Right+printedRuleColTol {
		return data.hull, true
	}
	wide := reading.Extent{Left: min(data.hull.Left, r.Left), Right: max(data.hull.Right, r.Right)}
	if info.geoWidthBP > 0 && wide.Right-wide.Left <= info.geoWidthBP+4 {
		return wide, true
	}
	return reading.Extent{}, false
}

func glyphBlocksRule(r pdfpaint.HorizontalRule, col reading.Extent, glyphs []placedGlyph) bool {
	nearBP := printedRuleNearPt / bpToPt
	for _, g := range glyphs {
		inCol := g.box[2] > col.Left-2 && g.box[0] < col.Right+2
		if inCol && g.box[3] > r.Top && g.box[1] < r.Bottom {
			return true
		}
		overRule := g.box[2] > r.Left-2 && g.box[0] < r.Right+2
		if overRule && g.box[3] > r.Top-nearBP && g.box[1] < r.Bottom+nearBP {
			return true
		}
	}
	return false
}

func (info *ruleDocInfo) belowBlock(data rulePageData, col reading.Extent, ruleBottom float64) (string, bool) {
	if id, ok := adjacentBlock(data, col, ruleBottom, false); ok {
		return id, true
	}
	leftSub, hasSub := info.leftSubColumn(col)
	if !hasSub {
		return "", false
	}
	return adjacentBlock(data, leftSub, ruleBottom, false)
}

func (info *ruleDocInfo) leftSubColumn(col reading.Extent) (reading.Extent, bool) {
	var subs []reading.Extent
	for _, c := range info.columns {
		if c.Left >= col.Left-printedRuleColTol && c.Right <= col.Right+printedRuleColTol &&
			c.Right-c.Left < (col.Right-col.Left)*0.75 {
			subs = append(subs, c)
		}
	}
	if len(subs) < 2 {
		return reading.Extent{}, false
	}
	return subs[0], true
}

func adjacentBlock(data rulePageData, col reading.Extent, ruleY float64, above bool) (string, bool) {
	edge, found := nearestGlyphEdge(data.glyphs, col, ruleY, above)
	if !found || figureBetween(data.figures, col, ruleY, edge, above) {
		return "", false
	}
	block := ""
	for _, g := range data.glyphs {
		if !inExtent(g.box, col) {
			continue
		}
		if !onAdjacentLine(g.box, ruleY, edge, above) {
			continue
		}
		if g.excluded || g.block == "" || (block != "" && block != g.block) {
			return "", false
		}
		block = g.block
	}
	return block, block != ""
}

func nearestGlyphEdge(glyphs []placedGlyph, col reading.Extent, ruleY float64, above bool) (float64, bool) {
	edge, found := 0.0, false
	for _, g := range glyphs {
		if !inExtent(g.box, col) {
			continue
		}
		if above && g.box[3] <= ruleY {
			if !found || g.box[3] > edge {
				edge, found = g.box[3], true
			}
		}
		if !above && g.box[1] >= ruleY {
			if !found || g.box[1] < edge {
				edge, found = g.box[1], true
			}
		}
	}
	return edge, found
}

func figureBetween(figures [][4]float64, col reading.Extent, ruleY, edge float64, above bool) bool {
	return slices.ContainsFunc(figures, func(f [4]float64) bool {
		if !inExtent(f, col) {
			return false
		}
		if above {
			return f[3] <= ruleY && f[3] > edge
		}
		return f[1] >= ruleY && f[1] < edge
	})
}

func inExtent(box [4]float64, col reading.Extent) bool {
	return box[2] > col.Left+2 && box[0] < col.Right-2
}

func onAdjacentLine(box [4]float64, ruleY, edge float64, above bool) bool {
	if above {
		return box[3] <= ruleY && box[3] >= edge-printedRuleLineTol
	}
	return box[1] >= ruleY && box[1] <= edge+printedRuleLineTol
}

func blockCrossesRule(glyphs []placedGlyph, col reading.Extent, block string, ruleY float64, above bool) bool {
	return slices.ContainsFunc(glyphs, func(g placedGlyph) bool {
		if g.block != block || !inExtent(g.box, col) {
			return false
		}
		if above {
			return g.box[3] <= ruleY
		}
		return g.box[1] >= ruleY
	})
}

func hasEdgeWideRule(node *paperdoc.Node, tail bool) bool {
	minW := int64(printedRuleMinW * 65536)
	start, end, step := 0, len(node.Content), 1
	if tail {
		start, end, step = len(node.Content)-1, -1, -1
	}
	for i := start; i != end; i += step {
		sp := node.Content[i]
		if sp == nil || paperdoc.BlankSpan(sp) {
			continue
		}
		return sp.Type == "rule" && sp.WidthSP != nil && *sp.WidthSP >= minW
	}
	return false
}

func makeRuleAfter(r pdfpaint.HorizontalRule, col reading.Extent, thicknessPt float64) *paperdoc.RuleAfter {
	colW := col.Right - col.Left
	share := min(1.0, (r.Right-r.Left)/colW)
	if share >= printedRuleFull {
		share = 1.0
	} else {
		share = math.Round(share*10000) / 10000
	}
	thickness := min(printedRuleMaxPt, max(0.01, math.Round(thicknessPt*100)/100))
	align := "left"
	if share >= printedRuleFull || math.Abs((r.Left-col.Left)-(col.Right-r.Right)) <= printedRuleAlign {
		align = "center"
	}
	return &paperdoc.RuleAfter{Width: share, ThicknessPt: thickness, Align: align}
}
