package papersource

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// The glyph owners (decision 105, glyphowner): each glyph of the glyph map with the node it belongs
// to. A glyph of a formula belongs to the formula's math node (its occurrence on the glyph's page);
// another glyph to the node of the reading block its flow item went into (reading.SlotKey).

// unknownPosition is the glyph map's flag for a glyph inside a literal-drawn box.
const unknownPosition = 8

// leafPreference ranks the nodes made from one reading block: the one that holds its text first.
var leafPreference = map[string]int{"paragraph": 1, "heading": 2, "float_caption": 3, "caption": 3, "display_math": 5}

// ownerIndex finds the nodes glyphs belong to.
type ownerIndex struct {
	blocks map[reading.SlotKey]string // reading block by flow item
	// decorations are the flow items excluded as page decoration: no node owns their glyphs.
	decorations map[reading.SlotKey]bool
	// qedAliases maps a QED mark's inner box owner (e.g. \qedsymbol set in math) to the symbol
	// flow items that carry it into a reading block.
	qedAliases map[int64][]slotRef
	// noteCalls are (owner, slot) flow items carrying a note mark (a \footnote call TeX set
	// inside a formula): their glyphs belong to the block that prints the note_reference (the
	// formula's host block), not to the formula (decision 105's formula rule, for a call the
	// MathML drops; papers6/1440).
	noteCalls map[[2]int64]bool
	formulas  map[[2]int64]string // math occurrence by formula and page
	// formulaNodes is a formula's node from its first occurrence that has one, by formula: a
	// later repeated copy (a longtable head re-set on each page) has no node of its own, and the
	// tree fill declares its glyphs unplaced against that canonical copy (papers6/0622).
	formulaNodes map[int64]string
	nodes        map[string]string // node id by inspection key
	math         map[string]bool   // formula nodes
	// tagPlans: a block node's dismantled-tag print sequence by block id (tagplan.go).
	tagPlans map[string]*tagPlan
	// flowBlocks: the block holding a flow item's spans now, for items whose original
	// block the reading joined into another (reading.FlowBlocks).
	flowBlocks map[reading.SlotKey]string
	leaves     map[string]int
	owners     *glyphowner.Owners
}

// glyphPictureColumn is the glyph map's picture column: the graphic limit that set each glyph.
type glyphPictureColumn []int64

// glyphMapPage is the part of a glyph map page the owners read.
type glyphMapPage struct {
	Page     int       `json:"page"`
	Height   int64     `json:"height"`
	Pictures [][]int64 `json:"pictures"`
	// Images are the boxes of all graphics and pictures, in shipout order.
	Images [][]int64 `json:"images"`
	// Drawings are the boxes of the pictures without a letter, each with the number of the images before it.
	Drawings [][]int64 `json:"drawings"`
	Rasters  [][]int64 `json:"rasters"`
	Leaders  [][]int64 `json:"leaders"`
	Glyphs   struct {
		Text      []string           `json:"text"`
		DX        []int64            `json:"dx"`
		DY        []int64            `json:"dy"`
		EX        []int64            `json:"ex"`
		Formula   []int64            `json:"formula"`
		Owner     []int64            `json:"owner"`
		Slot      []int64            `json:"slot"`
		Flags     []int64            `json:"flags"`
		Font      []int64            `json:"font"`
		Char      []int64            `json:"char"`
		BoxEntity []int64            `json:"box_entity"`
		Picture   glyphPictureColumn `json:"picture"`
		Copy      []int64            `json:"copy"`
	} `json:"glyphs"`
	// Metrics is each glyph's {width, height, depth} in sp before expansion, by "font:char".
	Metrics map[string][]int64 `json:"metrics"`
	// Fonts are TeX's names of the page's fonts and their sizes in sp, by id.
	Fonts map[string]struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	} `json:"fonts"`
	// Matrices holds the glyphs (1-based) drawn under a graphicx transform.
	Matrices map[string]any `json:"matrices"`
}

// GlyphOwners are the owners of every glyph of the final pass's glyph map; nil when the build
// has no glyph map or the collector recorded no owners (a glyph map from before decision 105).
func (s *Source) GlyphOwners(document *paperdoc.Document) (*glyphowner.Owners, error) {
	name := s.streamPath + ".glyphs.jsonl"
	if _, inventoried := s.manifest[name]; !inventoried || s.slotBlocks == nil || document == nil {
		return nil, nil
	}
	index := newOwnerIndex(document, s.retention, s.slotBlocks, s.leads)
	index.flowBlocks = s.flowBlocks
	index.decorations = s.ownerHints.decorations
	index.qedAliases = s.ownerHints.qedAliases
	index.noteCalls = s.ownerHints.noteCalls
	entities, err := s.printTree()
	if err != nil {
		return nil, err
	}
	tree := newTreeFill(ownerTreeNodes(document), entities)
	complete, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		if len(page.Glyphs.Owner) != len(page.Glyphs.Text) {
			return false, nil
		}
		if pageErr := index.page(page); pageErr != nil {
			return false, pageErr
		}
		if tree != nil {
			tree.boxes = append(tree.boxes, boxColumn(page))
			tree.formulas = append(tree.formulas, page.Glyphs.Formula)
			tree.decorated = append(tree.decorated, index.decorated(page))
		}
		return true, nil
	})
	if err != nil || !complete {
		return nil, err
	}
	if tree != nil {
		tree.tagTexts = s.ownerHints.tags
		tree.claimTags(index)
		tree.reown(index)
		tree.fillRounds(index)
	}
	index.owners.Pictures = drawnPictures(document, s.pictures)
	return index.owners, nil
}

// eachGlyphPage reads the final pass's glyph map page by page until visit says stop; false when it
// stopped.
func (s *Source) eachGlyphPage(visit func(glyphMapPage) (bool, error)) (bool, error) {
	file, err := s.openArtifact(s.streamPath + ".glyphs.jsonl")
	if err != nil {
		return false, err
	}
	defer func() { _ = file.Close() }()
	decoder := json.NewDecoder(file)
	for {
		var page glyphMapPage
		err := decoder.Decode(&page)
		if errors.Is(err, io.EOF) {
			return true, nil
		}
		if err != nil {
			return false, failuref("Invalid glyph map: %v", err)
		}
		ok, err := visit(page)
		if err != nil || !ok {
			return false, err
		}
	}
}

// ordinaryPDF is the probe's ordinary PDF, for reading the citation annotations inside cropped
// pictures. When the artifact cannot be resolved the loss is declared (a citation TeX set inside
// such a picture stays unlinked in its drawing), never swallowed; "" then keeps the picture
// step from warning again.
func (s *Source) ordinaryPDF() string {
	pdf, err := s.pdf()
	if err == nil {
		return pdf
	}
	if len(s.crops) > 0 && s.diagnostics != nil {
		s.diagnostics.Add("figure.citation_link_lost", "The ordinary PDF could not be read ("+err.Error()+"); a citation TeX set inside a cropped picture stays unlinked in its drawing", nil)
	}
	return ""
}

// drawnPictures are the document's images cropped from a drawn picture, with the picture's page
// and box: an image node takes its file's next picture, in the order of the nodes' ids.
func drawnPictures(document *paperdoc.Document, cropped map[string][]assets.DrawnPicture) []glyphowner.Picture {
	if len(cropped) == 0 || document == nil {
		return nil
	}
	cropped = maps.Clone(cropped)
	var pictures []glyphowner.Picture
	for _, id := range slices.Sorted(maps.Keys(document.Nodes)) {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		for _, image := range imageItems(node.Content, nil) {
			source, imageID := strPtr(image.Source), strPtr(image.ID)
			queue := cropped[source]
			if len(queue) == 0 || imageID == "" {
				continue
			}
			pictures = append(pictures, glyphowner.Picture{Node: imageID, Page: queue[0].Page, Box: queue[0].Box})
			cropped[source] = queue[1:]
		}
	}
	return pictures
}

// imageItems are the image items of a node's content, table cells' content included.
func imageItems(content []*paperdoc.Span, into []*paperdoc.Span) []*paperdoc.Span {
	for _, item := range content {
		if item == nil {
			continue
		}
		if item.Type == "image" {
			into = append(into, item)
		}
		if item.Grid != nil {
			for _, cell := range item.Grid.Cells {
				if cell != nil {
					into = imageItems(cell.Content, into)
				}
			}
		}
	}
	return into
}

func newOwnerIndex(document *paperdoc.Document, occurrences []MathOccurrence,
	blocks map[reading.SlotKey]string, leads map[string]string) *ownerIndex {
	index := &ownerIndex{blocks: blocks, formulas: map[[2]int64]string{}, nodes: map[string]string{}, math: map[string]bool{},
		tagPlans: map[string]*tagPlan{},
		leaves:   map[string]int{}, owners: &glyphowner.Owners{SchemaVersion: glyphowner.Version, Leaves: []string{}}}
	index.addOccurrences(occurrences, leads)
	index.rankNodes(document)
	index.formulaNodes = map[int64]string{}
	for _, occurrence := range occurrences {
		if occurrence.Formula <= 0 {
			continue
		}
		if _, seen := index.formulaNodes[occurrence.Formula]; seen {
			continue
		}
		id := occurrence.ID
		if lead, continued := leads[id]; continued {
			id = lead
		}
		if node := index.nodes[id]; node != "" {
			index.formulaNodes[occurrence.Formula] = node
		}
	}
	return index
}

// addOccurrences gives each formula page its occurrence's node, following continuations to their lead.
func (o *ownerIndex) addOccurrences(occurrences []MathOccurrence, leads map[string]string) {
	for _, occurrence := range occurrences {
		id := occurrence.ID
		// A line of a multline read into another formula's display belongs to that display's node.
		if lead, continued := leads[id]; continued {
			id = lead
		}
		for _, page := range occurrence.Pages {
			key := [2]int64{occurrence.Formula, page}
			if _, seen := o.formulas[key]; !seen {
				o.formulas[key] = id
			}
		}
	}
}

// rankNodes prefers, for each inspection key, the node whose type is nearest a leaf.
func (o *ownerIndex) rankNodes(document *paperdoc.Document) {
	rank := map[string]int{}
	if document == nil {
		return
	}
	for _, id := range slices.Sorted(maps.Keys(document.Nodes)) {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		key := nodeInspectionKey(node)
		preference, ranked := leafPreference[node.Type]
		if node.Type == "math" {
			preference, ranked = 0, true
			o.math[id] = true
		}
		if key == "" || !ranked {
			continue
		}
		if previous, seen := rank[key]; !seen || preference < previous {
			o.nodes[key], rank[key] = id, preference
		}
	}
	o.addTagPlans(document)
}

// continuationLeads are the reading's math_continuations by continuing occurrence: the first
// occurrence of its display.
func continuationLeads(rv ReadingView) map[string]string {
	leads := map[string]string{}
	for _, entry := range rv.MathContinuations {
		for _, row := range entry.Rows {
			leads[row] = entry.Occurrence
		}
	}
	return leads
}

// owner is the node of a glyph: its formula's, else its flow item's block's. A note call TeX
// set inside a formula (\footnote in a display) is no formula material (its MathML drops the
// mark, tex/relatex-notes.lua drop_marks): its glyph takes its flow item's block, the host
// block printing the note_reference. A glyph whose formula's occurrence the document
// consumed (a dismantled mixed tag row's inner formula, whose glyphs shipped inside the
// tag row's display conversion) takes the matching math child of its flow item's block.
func (o *ownerIndex) owner(page int, formula, owner, slot int64, text string) string {
	if o.decorations[reading.SlotKey{Owner: owner, Slot: slot, Page: int64(page)}] {
		return ""
	}
	if formula > 0 && !o.noteCalls[[2]int64{owner, slot}] {
		if node := o.nodes[o.formulas[[2]int64{formula, int64(page)}]]; node != "" {
			return node
		}
	}
	if owner <= 0 {
		return ""
	}
	block := o.blocks[reading.SlotKey{Owner: owner, Slot: slot, Page: int64(page)}]
	if o.nodes[block] == "" {
		if holder := o.flowBlocks[reading.SlotKey{Owner: owner, Slot: slot, Page: int64(page)}]; holder != "" {
			block = holder
		}
	}
	if block == "" {
		block = o.qedBlock(page, owner)
	}
	// A run-in title's glyphs belong to the title of their paragraph (decision 088, amendment 1).
	if base, title := strings.CutSuffix(block, reading.TitleSuffix); title {
		if node := o.nodes[base]; node != "" {
			return node + reading.TitleSuffix
		}
	}
	node := o.nodes[block]
	if node != "" && formula > 0 {
		if child := o.tagPlans[node].claim(formula, descentText(text)); child != "" {
			return child
		}
	}
	return node
}

// qedBlock finds the reading block holding the symbol item of a QED mark's inner box owner.
func (o *ownerIndex) qedBlock(page int, owner int64) string {
	for _, ref := range o.qedAliases[owner] {
		if block := o.blocks[reading.SlotKey{Owner: ref.Owner, Slot: ref.Slot, Page: int64(page)}]; block != "" {
			return block
		}
	}
	return ""
}

// page adds one glyph map page.
func (o *ownerIndex) page(page glyphMapPage) error {
	g := page.Glyphs
	size := len(g.Text)
	if len(g.DX) != size || len(g.DY) != size || len(g.Formula) != size || len(g.Slot) != size || len(g.Flags) != size {
		return failuref("Glyph map columns differ in length")
	}
	result := glyphowner.Page{Number: page.Page, X: make([]float64, size), Y: make([]float64, size),
		Text: g.Text, Leaf: make([]int, size)}
	x, y := int64(0), int64(0)
	pictures := pictureColumn(page)
	for at := range size {
		x, y = x+g.DX[at], y+g.DY[at]
		result.X[at], result.Y[at] = bigPoints(x), bigPoints(y)
		if g.Flags[at]&unknownPosition != 0 {
			result.Unknown = append(result.Unknown, at)
		}
		// A glyph a picture drew is the picture's own text (decision 162): its export is the figure, not a
		// document node, and the print tree's fill leaves a TikZ picture's glyphs to the figure (reown).
		if pictures[at] > 0 {
			continue
		}
		if node := o.owner(page.Page, g.Formula[at], g.Owner[at], g.Slot[at], g.Text[at]); node != "" {
			result.Leaf[at] = o.leaf(node)
		}
	}
	inheritBroken(result.Leaf, g.Owner, g.Formula)
	o.inheritFormulaLineEndHyphens(&result, page)
	inheritLineEndHyphens(&result, g.Owner, g.Formula, o.decorated(page))
	inheritPageBreakLigature(result, g.Owner, g.Formula)
	result.Text = compatibleGlyphTexts(g.Text)
	o.owners.Pages = append(o.owners.Pages, result)
	return nil
}

// pictureColumn is a page's picture column (the graphic limit that set each glyph, 0 for the document's
// text): zeros when the map has none (decision 162 added it after decision 105).
func pictureColumn(page glyphMapPage) glyphPictureColumn {
	if len(page.Glyphs.Picture) == len(page.Glyphs.Text) {
		return page.Glyphs.Picture
	}
	return make(glyphPictureColumn, len(page.Glyphs.Text))
}

// compatibleGlyphTexts spells each glyph's text as NFKC does, the form the native checks read: one
// glyph can paint several characters (an ellipsis "…" is three periods, a ligature "ﬁ" two letters).
// The owners keep one entry per glyph, so it must hold the characters that entry stands for;
// otherwise the alignment finds a second character of the glyph with no owner and fails.
func compatibleGlyphTexts(texts []string) []string {
	result := make([]string, len(texts))
	for at, text := range texts {
		result[at] = norm.NFKC.String(text)
	}
	return result
}

// brokenRun bounds the glyphs without a flow item that take the node around them.
const brokenRun = 2

// inheritBroken gives the glyphs TeX made at a line break without a flow item (a discretionary's
// hyphen and post-break text: "dif-" / "ferent" from a broken ff ligature) the node of the glyphs
// on both sides when that is one node.
func inheritBroken(leaves []int, owners, formulas []int64) {
	for start := 1; start < len(leaves); start++ {
		if leaves[start] != 0 || leaves[start-1] == 0 {
			continue
		}
		end := start
		for end < len(leaves) && end-start < brokenRun && leaves[end] == 0 && owners[end] == 0 && formulas[end] == 0 {
			end++
		}
		if end > start && end < len(leaves) && leaves[end] == leaves[start-1] {
			for at := start; at < end; at++ {
				leaves[at] = leaves[start-1]
			}
		}
	}
}

// bigPoints is a length in sp as bp, to the hundredth.
func bigPoints(sp int64) float64 {
	return math.Round(geometry.SPToBP(float64(sp))*100) / 100
}

// leaf is the 1-based leaf of node, added when new.
func (o *ownerIndex) leaf(node string) int {
	leaf, seen := o.leaves[node]
	if !seen {
		o.owners.Leaves = append(o.owners.Leaves, node)
		leaf = len(o.owners.Leaves)
		o.leaves[node] = leaf
	}
	return leaf
}

// inheritFormulaLineEndHyphens gives a line-end hyphen TeX set after an inline formula, with no flow item and no
// formula material, the node of the flow item beside it: the \- discretionary between two formulas is the
// paragraph's text, not the formula's (the formula's MathML prints no hyphen), so inheritLineEndHyphens must not
// give it the formula's math node.
func (o *ownerIndex) inheritFormulaLineEndHyphens(page *glyphowner.Page, glyphs glyphMapPage) {
	g := glyphs.Glyphs
	for at := 1; at < len(page.Leaf); at++ {
		if page.Leaf[at] != 0 || g.Owner[at] != 0 || g.Formula[at] != 0 || !lineHyphen(page.Text[at]) {
			continue
		}
		if at+1 < len(page.Leaf) && page.Y[at+1] == page.Y[at] {
			continue
		}
		if !o.mathLeaf(page.Leaf[at-1]) {
			continue
		}
		if node := o.flowNode(glyphs.Page, at, glyphs); node != "" {
			page.Leaf[at] = o.leaf(node)
		}
	}
}

// mathLeaf says whether a 1-based leaf names a formula node.
func (o *ownerIndex) mathLeaf(leaf int) bool {
	return leaf > 0 && leaf <= len(o.owners.Leaves) && o.math[o.owners.Leaves[leaf-1]]
}

// flowNode is the node of the reading block of the pre-break flow item before a line-end hyphen, "" for none.
func (o *ownerIndex) flowNode(number, at int, glyphs glyphMapPage) string {
	g := glyphs.Glyphs
	near := at - 1
	if near < 0 || near >= len(g.Owner) || g.Owner[near] <= 0 {
		return ""
	}
	block := o.blocks[reading.SlotKey{Owner: g.Owner[near], Slot: g.Slot[near], Page: int64(number)}]
	return o.nodes[block]
}

// inheritLineEndHyphens gives a hyphen TeX made at a line break without a flow item (a discretionary's pre-break
// text) the node of the glyph before it when the next glyph starts another line or the page ends: the break led
// into a footnote or float, not back into the paragraph, so inheritBroken finds no node on both sides. When the
// glyph before it is a page decoration's (its flow item is an excluded_page_decoration), that glyph owns no node
// either: the hyphen is a glyph TeX shipped for the decoration, so it is declared unplaced (Unknown), as the
// decoration's recorded glyphs are excluded by their flow items.
func inheritLineEndHyphens(page *glyphowner.Page, owners, formulas []int64, decorated []bool) {
	added := false
	for at := 1; at < len(page.Leaf); at++ {
		if page.Leaf[at] != 0 || owners[at] != 0 || formulas[at] != 0 || !lineHyphen(page.Text[at]) {
			continue
		}
		if at+1 < len(page.Leaf) && page.Y[at+1] == page.Y[at] {
			continue
		}
		if page.Leaf[at-1] != 0 {
			page.Leaf[at] = page.Leaf[at-1]
		} else if at-1 < len(decorated) && decorated[at-1] {
			page.Unknown = append(page.Unknown, at)
			added = true
		}
	}
	if added {
		slices.Sort(page.Unknown)
	}
}

// inheritPageBreakLigature gives a ligature glyph that carries a flow item but no node the node of the glyph after it
// when both are one flow item's: the fi after a hyphen at a page break ("ef-" / "ficient") keeps the flow slot of the
// word's first page, so no block of the new page holds it, while the word's later glyphs do.
func inheritPageBreakLigature(page glyphowner.Page, owners, formulas []int64) {
	for at := 0; at+1 < len(page.Leaf); at++ {
		if page.Leaf[at] != 0 || owners[at] <= 0 || formulas[at] != 0 || utf8.RuneCountInString(page.Text[at]) < 2 {
			continue
		}
		if owners[at+1] == owners[at] && formulas[at+1] == 0 {
			page.Leaf[at] = page.Leaf[at+1]
		}
	}
}

// lineHyphen says whether a glyph's text is a hyphen a line break sets.
func lineHyphen(text string) bool { return text == "-" || text == "\u2010" || text == "\u00ad" }

// ownerTreeNodes reads the document for the tree fill (treeNodes).
func ownerTreeNodes(document *paperdoc.Document) treeNodes {
	result := treeNodes{math: map[string]bool{}, tagged: map[string]string{}, cells: map[int64]string{}}
	if document == nil {
		return result
	}
	for id, node := range document.Nodes {
		if node == nil {
			continue
		}
		if node.Type == "math" {
			result.math[id] = true
		}
		result.addCells(id, node)
		if node.Type == "display_math" && printsText(node) {
			for _, span := range node.Content {
				if span != nil && span.Type == "math" && span.Node != nil {
					result.tagged[*span.Node] = id
				}
			}
		}
	}
	return result
}

// printsText says whether a node's content holds a text span with a printable character.
func printsText(node *paperdoc.Node) bool {
	for _, span := range node.Content {
		if span == nil || span.Type != "text" || span.Text == nil {
			continue
		}
		for _, char := range *span.Text {
			if char > ' ' {
				return true
			}
		}
	}
	return false
}

// addCells records the rich cells of a block's table grids.
func (n treeNodes) addCells(id string, node *paperdoc.Node) {
	for _, span := range node.Content {
		if span == nil || span.Type != "table_grid" || span.Grid == nil {
			continue
		}
		for _, cell := range span.Grid.Cells {
			serial := cellSourceSerial(cell)
			if serial <= 0 {
				continue
			}
			if previous, seen := n.cells[serial]; seen && previous != id {
				n.cells[serial] = ""
				continue
			}
			n.cells[serial] = id
		}
	}
}

// slotRef names a flow item (owner, 1-based slot) independent of the page it ships on.
type slotRef struct{ Owner, Slot int64 }

// qedBox is the inner flow candidate captured right before a QED symbol_candidate.
type qedBox struct {
	owner int64
	text  string
}

// ownerHints are the records the glyph owners read beside the reading: the flow items (owner, slot, page) the
// collector excluded as page decoration (excluded_page_decoration: a running head, a folio), whose glyphs belong to
// no node whatever block the reading bound them to; per box entity, the texts of the display tags TeX set in
// it (flow items all marked tag, \maketag@@@ and \@eqnnum), whose glyphs the display_math block prints; and
// qedAliases mapping a QED symbol's inner box owner to the symbol flow item that carries it into a block.
type ownerHints struct {
	decorations map[reading.SlotKey]bool
	tags        map[int64][]string
	qedAliases  map[int64][]slotRef
	qedFilled   map[slotRef]bool
	// noteCalls are the (owner, slot) flow items carrying a note mark, read-owner hints by flow
	// item (no page: a candidate ships on the pages its occurrences print).
	noteCalls map[[2]int64]bool
	// mathPlaces is where the source of each formula is, for the declarations about it.
	mathPlaces map[int64]string
	// program says which paragraphs are the lines of an algorithm (programlines.go).
	program programHints
	// quotations tells what stands in a quotation (quotations.go).
	quotations quotationHints
	hungLabels map[int64]hungLabel // by the item, of the package tasks (hunglabels.go)
	// contents are the lists of contents each paragraph owner was set in.
	contents map[int64][]int64
	// parents are the contexts (lists, items, theorems, floats) with the one each was opened in.
	parents map[int64]int64
}

func readOwnerHints(records []OwnerStreamRecord) ownerHints {
	hints := ownerHints{
		decorations: map[reading.SlotKey]bool{},
		tags:        map[int64][]string{},
		qedAliases:  map[int64][]slotRef{},
		qedFilled:   map[slotRef]bool{},
		noteCalls:   map[[2]int64]bool{},
		mathPlaces:  map[int64]string{},
		program:     readProgramHints(records),
		quotations:  readQuotations(records),
		hungLabels:  readHungLabels(records),
		parents:     map[int64]int64{},
	}
	hints.contents, _ = ownersWithin(records, contentsRange)
	qedSources := map[int64]qedBox{}
	qedNames := map[int64]bool{}
	var lastBox qedBox
	for _, record := range records {
		switch {
		case record.Kind == contextRecord:
			hints.parents[record.Owner] = record.Parent
		case record.Kind == "math":
			hints.mathPlaces[record.Formula] = record.Place
		case record.Code == "excluded_page_decoration":
			if record.HasOwner && record.HasSlot && record.HasPage {
				hints.decorations[reading.SlotKey{Owner: record.Owner, Slot: record.Slot, Page: record.Page}] = true
			}
		case record.Kind == "symbol_candidate" && record.Name == "qed":
			if record.HasSymbol && record.Symbol > 0 {
				qedNames[record.Symbol] = true
				if lastBox.owner > 0 {
					qedSources[record.Symbol] = lastBox
				}
			}
			lastBox = qedBox{}
		case record.Kind == "flow_candidate":
			if box, text := tagText(record); text != "" {
				hints.tags[box] = append(hints.tags[box], text)
			}
			addNoteCalls(hints.noteCalls, record)
			addQEDAliases(hints.qedAliases, qedSources, record)
			addQEDFilled(hints.qedFilled, qedNames, record)
			lastBox = qedBoxCandidate(record)
		}
	}
	return hints
}

// qedBoxCandidate returns the owner and text of a math/hbox flow candidate holding only text items
// (the inner box of a \qedsymbol set in math, e.g. $\blacksquare$), zero otherwise.
func qedBoxCandidate(record OwnerStreamRecord) qedBox {
	if (record.Group != "math" && record.Group != "hbox") || record.Owner <= 0 || len(record.Items) == 0 {
		return qedBox{}
	}
	var text strings.Builder
	for _, item := range record.Items {
		if item.Type != "text" {
			return qedBox{}
		}
		text.WriteString(item.Text)
	}
	if text.Len() == 0 {
		return qedBox{}
	}
	return qedBox{owner: record.Owner, text: text.String()}
}

// addQEDAliases links a QED mark's inner box owner to every flow item carrying that symbol with matching text.
func addQEDAliases(aliases map[int64][]slotRef, sources map[int64]qedBox, record OwnerStreamRecord) {
	if record.Owner <= 0 || len(sources) == 0 {
		return
	}
	for idx, item := range record.Items {
		if item.Type != "symbol" || !item.HasSymbol {
			continue
		}
		if src, found := sources[item.Symbol]; found && item.Text == src.text {
			aliases[src.owner] = append(aliases[src.owner], slotRef{Owner: record.Owner, Slot: int64(idx + 1)})
		}
	}
}

// tagText is the box entity and text of a flow item that holds only tag material, "" otherwise.
func tagText(record OwnerStreamRecord) (int64, string) {
	if record.BoxEntity <= 0 || len(record.Items) == 0 {
		return 0, ""
	}
	var text strings.Builder
	for _, item := range record.Items {
		if !item.Tag {
			return 0, ""
		}
		text.WriteString(item.Text)
	}
	return record.BoxEntity, text.String()
}

// decorated marks the glyphs of a page whose flow item the collector excluded as page decoration.
func (o *ownerIndex) decorated(page glyphMapPage) []bool {
	marks := make([]bool, len(page.Glyphs.Text))
	for at := range marks {
		if at < len(page.Glyphs.Owner) && at < len(page.Glyphs.Slot) {
			marks[at] = o.decorations[reading.SlotKey{Owner: page.Glyphs.Owner[at], Slot: page.Glyphs.Slot[at], Page: int64(page.Page)}]
		}
	}
	return marks
}

func strPtr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// addNoteCalls records the (owner, slot) flow items of record that carry a note mark: a \footnote call
// TeX set inside a formula, whose glyph belongs to its block (papers6/1440).
func addNoteCalls(calls map[[2]int64]bool, record OwnerStreamRecord) {
	if record.Owner <= 0 {
		return
	}
	for at, item := range record.Items {
		if item.HasNoteMark && item.NoteMark > 0 {
			calls[[2]int64{record.Owner, int64(at + 1)}] = true
		}
	}
}
