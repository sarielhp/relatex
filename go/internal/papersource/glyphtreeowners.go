package papersource

import (
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/glyphowner"

	"github.com/sarielhp/relatex/internal/printtree"
)

// Glyphs TeX shipped inside a recorded container whose flow item the reading bound to no block take their owner
// from the print tree (decision 200: the tree file's entities and the glyph map's box_entity column):
//
//   - a glyph of a display box beside its formula (an equation tag) belongs to the display_math block of the
//     formula nearest its baseline in that display, when that block prints text of its own (the tag);
//   - a glyph of a rich table cell belongs to the block whose table grid holds that cell (the cell entity's info
//     "cell" is the grid cell's source_cell);
//   - a glyph of another container (row, minipage, list, item, label) belongs to the leaf owning most glyphs of the
//     nearest such container;
//   - anything else, and anything inside a float, note, picture or formula box with no owned glyph, keeps no owner.
//
// The glyph partition check (lib/relatex/partition_check.rb) refuses a printed glyph no node claims.

// treeStops are the box entities a container walk does not cross: their glyphs belong to other blocks.
var treeStops = map[string]bool{"float": true, "note": true, "picture": true, "formula": true, "caption": true}

// treeFill is the fill state of one glyph map.
type treeFill struct {
	entities map[int64]*printtree.Entity
	boxes    [][]int64 // per owner page, the glyphs' box entities
	formulas [][]int64 // per owner page, the glyphs' formula column
	// decorated marks, per owner page, the glyphs of flow items excluded as page decoration: no fill gives them a node.
	decorated [][]bool
	// tagTexts are the texts of the display tags TeX set in each box entity (ownerHints.tags).
	tagTexts map[int64][]string
	// counts are, per container entity, the glyphs each non-formula leaf owns inside it.
	counts map[int64]map[int]int
	// tagged maps a formula node to the display_math block that prints its tag.
	tagged map[string]string
	math   map[string]bool
	// cells maps a rich cell serial to the block whose table grid holds it; "" when two blocks claim it.
	cells map[int64]string
}

// treeNodes are what the fill reads of the document: its formula nodes, the display_math block that prints each
// formula's tag, and the block whose table grid holds each rich cell ("" when two blocks claim it).
type treeNodes struct {
	math   map[string]bool
	tagged map[string]string
	cells  map[int64]string
}

// newTreeFill indexes the entities; nil without entities.
func newTreeFill(nodes treeNodes, entities []printtree.Entity) *treeFill {
	if len(entities) == 0 {
		return nil
	}
	fill := &treeFill{entities: make(map[int64]*printtree.Entity, len(entities)), counts: map[int64]map[int]int{},
		tagged: nodes.tagged, math: nodes.math, cells: nodes.cells}
	for i := range entities {
		fill.entities[entities[i].ID] = &entities[i]
	}
	return fill
}

// fillRounds counts and fills twice: the second round counts what the first gave a rich cell's block, so a row's own
// glyphs (longtable's @{} separator text between cells, papers3/0655) take the block of the cells beside them.
func (f *treeFill) fillRounds(o *ownerIndex) {
	for range 2 {
		f.counts = map[int64]map[int]int{}
		f.count(o)
		f.fill(o)
	}
}

// count adds the owned glyphs of every page to their containers.
func (f *treeFill) count(o *ownerIndex) {
	for p, page := range o.owners.Pages {
		for at, leaf := range page.Leaf {
			if leaf == 0 || f.math[o.owners.Leaves[leaf-1]] {
				continue
			}
			for id := f.boxes[p][at]; id > 0; {
				entity := f.entities[id]
				if entity == nil || treeStops[entity.Type] || entity.Type == "display" {
					break
				}
				if f.counts[id] == nil {
					f.counts[id] = map[int]int{}
				}
				f.counts[id][leaf]++
				id = entity.Parent
			}
		}
	}
}

// claimTags gives a display tag TeX set as formula material (the glyph map's formula column is the display's:
// emulateapj's and aastex's \eqno, papers3/0669) to the display_math block that prints it: within the box entity a
// flow item of tag material names (ownerHints.tags), the last run of glyphs that spells the tag's text.
func (f *treeFill) claimTags(o *ownerIndex) {
	for box, texts := range f.tagTexts {
		formula := f.entities[box]
		if formula == nil || formula.Type != "formula" {
			continue
		}
		for p := range o.owners.Pages {
			page := &o.owners.Pages[p]
			var inBox []int
			for at := range page.Leaf {
				if f.boxes[p][at] == box {
					inBox = append(inBox, at)
				}
			}
			rest := inBox
			for _, text := range texts {
				rest = f.claimTag(o, page, [2][]int{inBox, rest}, text, formula.InfoInt("formula"))
			}
		}
	}
}

// claimTag gives the last run of glyphs among those of the box that spells text to the block printing the formula's tag, and returns those no
// text has claimed yet. The same number may be named twice, in its pieces and whole (papers6/0741), so all glyphs of the box are looked at
// first; then the unclaimed ones, as the brackets of a tag whose number has a box of its own, \renewcommand{\theequation}{\mbox{…}}, are
// the next text, "()" (papers4/0935).
func (f *treeFill) claimTag(o *ownerIndex, page *glyphowner.Page, glyphs [2][]int, text string, formula int64) []int {
	want := strings.Join(strings.Fields(text), "")
	block := f.tagged[o.owner(page.Number, formula, 0, 0, "")]
	if want == "" || block == "" {
		return glyphs[1]
	}
	for _, among := range glyphs {
		run := lastSpelling(page.Text, among, want)
		if run == nil {
			continue
		}
		for _, at := range run {
			page.Leaf[at] = o.leaf(block)
		}
		return slices.DeleteFunc(slices.Clone(glyphs[1]), func(at int) bool { return slices.Contains(run, at) })
	}
	return glyphs[1]
}

// lastSpelling is the last run among the glyphs whose letters spell a text; nil for none.
func lastSpelling(letters []string, glyphs []int, want string) []int {
	for end := len(glyphs); end > 0; end-- {
		spelled := ""
		for start := end - 1; start >= 0 && len(spelled) < len(want); start-- {
			spelled = letters[glyphs[start]] + spelled
			if spelled == want {
				return glyphs[start:end]
			}
		}
	}
	return nil
}

// reown gives a glyph TeX set inside a formula's box without formula material (the hyphen of \text{rel-sup},
// papers3/0776; a minus TeX broke after: the glyph map's formula column is 0 and its flow item another block's) to the
// math node of the nearest enclosing formula that has one. A display's \eqno sits in a math entity of its own below
// the formula and is left to fill.
func (f *treeFill) reown(o *ownerIndex) {
	for p := range o.owners.Pages {
		page := &o.owners.Pages[p]
		for at := range page.Leaf {
			formula := f.formulas[p][at]
			// An unowned glyph of a formula with no node of its own (an xy-pic diagram object held in a display) is
			// read with the formula around it too; an exported TikZ picture is a figure only.
			inner := formula != 0 && page.Leaf[at] == 0 && o.owner(page.Number, formula, 0, 0, "") == ""
			if (formula != 0 && !inner) || f.decorated[p][at] {
				continue
			}
			node, repeated := f.formulaNode(o, page, f.enclosingFormulas(f.boxes[p][at]), f.boxes[p][at])
			switch {
			case repeated:
				if !slices.Contains(page.Unknown, at) {
					page.Unknown = append(page.Unknown, at)
				}
			case node != "":
				page.Leaf[at] = o.leaf(node)
			case !inner:
				if leaf := f.betweenFormula(o, page, p, at); leaf != 0 {
					page.Leaf[at] = leaf
				}
			}
		}
		slices.Sort(page.Unknown)
	}
}

// formulaNode is the math node of the first of formulas that has one on the page, "" for none. A
// repeated copy whose occurrence the grid dropped (a longtable head re-set on later pages,
// papers6/0622) has none on its page: repeated reports it, and the glyph takes no leaf of its own
// (declared unplaced above) — the canonical copy's node already claims the formula's glyphs once,
// as the head cell's text is read per fragment. A glyph inside a picture is no repeated copy.
func (f *treeFill) formulaNode(o *ownerIndex, page *glyphowner.Page, formulas []int64, box int64) (string, bool) {
	for _, formula := range formulas {
		if node := o.owner(page.Number, formula, 0, 0, ""); node != "" {
			return node, false
		}
	}
	if f.inPicture(box) {
		return "", false
	}
	for _, formula := range formulas {
		if _, repeated := o.formulas[[2]int64{formula, int64(page.Number)}]; repeated && o.formulaNodes[formula] != "" {
			return "", true
		}
	}
	return "", false
}

// betweenFormula is the math leaf of the glyphs on both sides of a glyph TeX set in a display's math without formula
// material, on their baseline: a hyphen TeX broke in a row's \text{} that the row's line never took (papers6/0519's
// "\u2200-quantification" in an alignat tag); 0 otherwise or inside a picture.
func (f *treeFill) betweenFormula(o *ownerIndex, page *glyphowner.Page, p, at int) int {
	if at == 0 || at+1 >= len(page.Leaf) || f.displayOf(f.boxes[p][at]) == 0 || f.inPicture(f.boxes[p][at]) {
		return 0
	}
	before, after := page.Leaf[at-1], page.Leaf[at+1]
	if before == 0 || before != after || !f.math[o.owners.Leaves[before-1]] || page.Y[at-1] != page.Y[at] || page.Y[at+1] != page.Y[at] {
		return 0
	}
	return before
}

// inPicture says whether box entity id sits inside a picture entity before any enclosing math entity.
func (f *treeFill) inPicture(id int64) bool {
	for steps := 0; id > 0 && steps < 64; steps++ {
		entity := f.entities[id]
		if entity == nil || entity.Type == "math" {
			return false
		}
		if entity.Type == "picture" {
			return true
		}
		id = entity.Parent
	}
	return false
}

// enclosingFormulas are the formula numbers of the formula entities around box entity id, innermost first, up to a
// math entity (an \eqno), a float, note, caption or non-xy picture; an xy-pic diagram held in a display is crossed.
func (f *treeFill) enclosingFormulas(id int64) []int64 {
	var formulas []int64
	for steps := 0; id > 0 && steps < 64; steps++ {
		entity := f.entities[id]
		if entity == nil || entity.Type == "math" || (treeStops[entity.Type] && entity.Type != "formula" &&
			(entity.Type != "picture" || entity.Info["picture_kind"] != "xy")) {
			return formulas
		}
		if entity.Type == "formula" && entity.InfoInt("formula") > 0 {
			formulas = append(formulas, entity.InfoInt("formula"))
		}
		id = entity.Parent
	}
	return formulas
}

// fill gives the unowned glyphs of every page their container's owner.
func (f *treeFill) fill(o *ownerIndex) {
	for p := range o.owners.Pages {
		page := &o.owners.Pages[p]
		unknown := map[int]bool{}
		for _, at := range page.Unknown {
			unknown[at] = true
		}
		for at, leaf := range page.Leaf {
			if leaf != 0 || f.decorated[p][at] {
				continue
			}
			if node := f.owner(o, p, at, !unknown[at]); node != "" {
				page.Leaf[at] = o.leaf(node)
			}
		}
	}
}

// owner is the node an unowned glyph's containers give it, or "". A glyph of unknown position (inside a
// literal-drawn box such as a tcolorbox) takes only a display tag's block: it is not placed in any other container.
func (f *treeFill) owner(o *ownerIndex, p, at int, placed bool) string {
	for id := f.boxes[p][at]; id > 0; {
		entity := f.entities[id]
		if entity == nil {
			return ""
		}
		// A glyph inside a picture is the picture's own text, never its display's tag or an outer
		// container's text (decision 162: an exported picture is a figure only; held xy-pic displays
		// are owned by reown before fill runs).
		if f.inPicture(id) {
			return ""
		}
		// A glyph inside a display formula's box that TeX did not set as formula material (the glyph map's formula
		// column is 0: \eqno, \@eqnnum, \maketag@@@) is the display's tag: the block that prints it, else the container
		// holding the display (a cell whose grid prints the tag beside the formula, papers5/1263).
		if display := f.displayOf(id); display != 0 && (entity.Type == "formula" || entity.Type == "display") {
			if block := f.tag(o, p, at, display); block != "" {
				return block
			}
			id = f.entities[display].Parent
			continue
		}
		if !placed {
			id = entity.Parent
			continue
		}
		switch {
		// A caption set in a table cell (a subfigure's caption in a tabular of panels) is read with its grid: this
		// walk crosses it to the cell; counting owned glyphs does not.
		case treeStops[entity.Type] && entity.Type != "caption":
			return ""
		case entity.Type == "cell" && f.cells[entity.InfoInt("cell")] != "":
			return f.cells[entity.InfoInt("cell")]
		case len(f.counts[id]) > 0:
			return o.owners.Leaves[majority(f.counts[id])-1]
		}
		id = entity.Parent
	}
	return ""
}

// tag is the display_math block printing the tag of the formula nearest the glyph's baseline in the same display,
// among the display's formulas whose block prints a tag (an eqnarray's number set at the top of the next column,
// papers/0210, is nearer another row).
func (f *treeFill) tag(o *ownerIndex, p, at int, display int64) string {
	page := o.owners.Pages[p]
	best, bestY, bestX := "", math.Inf(1), math.Inf(1)
	for other, leaf := range page.Leaf {
		if leaf == 0 || f.tagged[o.owners.Leaves[leaf-1]] == "" || !f.within(f.boxes[p][other], display) {
			continue
		}
		dy, dx := math.Abs(page.Y[other]-page.Y[at]), math.Abs(page.X[other]-page.X[at])
		if dy < bestY || (dy == bestY && dx < bestX) {
			best, bestY, bestX = o.owners.Leaves[leaf-1], dy, dx
		}
	}
	if best == "" {
		best = f.lastFormulaBefore(o, p, display)
	}
	return f.tagged[best]
}

// lastFormulaBefore is the math node of the last formula glyph of the display on the pages before page p: a tag TeX
// set alone at the top of the next page (an eqnarray's last row broken from its number, papers/0210).
func (f *treeFill) lastFormulaBefore(o *ownerIndex, p int, display int64) string {
	for q := p - 1; q >= 0; q-- {
		page := o.owners.Pages[q]
		for other := range slices.Backward(page.Leaf) {
			leaf := page.Leaf[other]
			if leaf != 0 && f.tagged[o.owners.Leaves[leaf-1]] != "" && f.within(f.boxes[q][other], display) {
				return o.owners.Leaves[leaf-1]
			}
		}
	}
	return ""
}

// within says whether box entity id is container or inside it.
func (f *treeFill) within(id, container int64) bool {
	for steps := 0; id > 0 && steps < 64; steps++ {
		if id == container {
			return true
		}
		entity := f.entities[id]
		if entity == nil {
			return false
		}
		id = entity.Parent
	}
	return false
}

// majority is the leaf with the most glyphs, the lowest on a tie.
func majority(counts map[int]int) int {
	best, most := 0, -1
	for leaf, n := range counts {
		if n > most || (n == most && leaf < best) {
			best, most = leaf, n
		}
	}
	return best
}

// boxColumn is a page's box_entity column, zeros when the map has none.
func boxColumn(page glyphMapPage) []int64 {
	if len(page.Glyphs.BoxEntity) == len(page.Glyphs.Text) {
		return page.Glyphs.BoxEntity
	}
	return make([]int64, len(page.Glyphs.Text))
}

// displayOf is the display entity holding box entity id, or 0; it does not cross a picture.
func (f *treeFill) displayOf(id int64) int64 {
	for steps := 0; id > 0 && steps < 64; steps++ {
		entity := f.entities[id]
		if entity == nil || entity.Type == "picture" {
			return 0
		}
		if entity.Type == "display" {
			return id
		}
		id = entity.Parent
	}
	return 0
}
