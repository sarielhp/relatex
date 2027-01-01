package tables

import (
	"errors"
	"fmt"
	"sort"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Membership is where each flow item of a table was set, read from the print tree (decision 200, plan step E2 tables):
// a glyph is the member of the nearest cell, row or table on its box chain, and a note on the way makes it no table's
// (a footnote body set in a cell prints at the page foot). A row's own glyphs are what its column template sets beside
// the cells (an `@{...}` or `!{...}` insertion): they print with the cell whose alignment entry holds them, the cell
// before them in the row (an insertion between two columns ends the first one's entry), or the row's first cell for
// text before it (a leading `@{...}`). The table's own glyphs (a \noalign line between two rows) belong to no cell.
// A flow item takes its first glyph's place on each page it ships on; the copy ordinal is that glyph's.
type Membership struct {
	treed  bool
	places map[slotRef]areas.TablePlace
}

// slotRef is a flow item on a page: a copied box (a repeated longtable head) ships the same owner and slot again on
// another page. Two copies on one page (\usebox twice) share a key: the first wins.
type slotRef struct{ owner, slot, page int64 }

// container is a glyph's nearest table entity: a cell, a row (its own text) or a table (a \noalign line).
type container struct {
	kind   string
	entity *printtree.Entity
}

// rowCopy is a row as it shipped on a page: a repeated head's row ships on several pages. The glyphs' copy ordinal is not
// part of it: a formula's glyphs in a cell can be copies of a box (papers/0134: copies 1 and 2 of a cell's math, at
// use 0) while the row's own text beside them is copy 0.
type rowCopy struct{ row, page int64 }

// NewMembership reads the members of every table glyph. Without entities or glyphs the membership is untreed and
// places nothing.
func NewMembership(entities []printtree.Entity, leaves []printtree.Leaf) *Membership {
	m := &Membership{treed: len(entities) > 0 && len(leaves) > 0, places: map[slotRef]areas.TablePlace{}}
	if !m.treed {
		return m
	}
	tree := printtree.Build(entities, leaves, 0)
	rows := &rowCells{last: map[rowCopy]int64{}, pending: map[rowCopy][]slotRef{}, open: map[rowCopy]*textRun{}, places: m.places}
	for _, i := range leafOrder(leaves) {
		m.readLeaf(tree, leaves[i], rows)
	}
	m.clearPending(rows)
	m.settleInsertions(tree, rows.runs)
	return m
}

// leafOrder indexes the leaves in page and index order.
func leafOrder(leaves []printtree.Leaf) []int {
	order := make([]int, len(leaves))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		left, right := leaves[order[a]], leaves[order[b]]
		return left.Page < right.Page || (left.Page == right.Page && left.Index < right.Index)
	})
	return order
}

// readLeaf records the place of one shipped glyph.
func (m *Membership) readLeaf(tree *printtree.Tree, leaf printtree.Leaf, rows *rowCells) {
	found, ok := nearest(tree, leaf.BoxEntity)
	if !ok || leaf.Owner == 0 {
		return
	}
	page := int64(leaf.Page)
	// Every cell around the glyph has now printed: a cell holding only a nested table has no glyph of its own.
	for _, entity := range tree.Chain(leaf.BoxEntity) {
		if entity.Type == "cell" {
			rows.enter(rowCopy{entity.Parent, page}, infoInt(entity, "cell"))
		}
	}
	ref := slotRef{leaf.Owner, leaf.Slot, page}
	if _, seen := m.places[ref]; seen {
		return
	}
	place := areas.TablePlace{Table: infoInt(found.entity, "table"), Copy: leaf.Copy}
	switch found.kind {
	case "cell":
		place.Cell = infoInt(found.entity, "cell")
	case "row":
		shipped := rowCopy{found.entity.ID, page}
		place.Cell, place.Inserted = rows.last[shipped], true
		if place.Cell == 0 {
			rows.pending[shipped] = append(rows.pending[shipped], ref)
		}
		rows.print(shipped, found.entity, ref, leaf.Text)
	}
	m.places[ref] = place
}

// clearPending leaves a row's own text the table's own when no cell printed beside it.
func (m *Membership) clearPending(rows *rowCells) {
	for _, refs := range rows.pending {
		for _, ref := range refs {
			place := m.places[ref]
			place.Inserted = false
			m.places[ref] = place
		}
	}
}

// rowCells follows, per shipped row, the last of its cells that printed, the row's own text waiting for its first, and the runs of that text.
type rowCells struct {
	last    map[rowCopy]int64
	pending map[rowCopy][]slotRef
	open    map[rowCopy]*textRun
	runs    []*textRun
	places  map[slotRef]areas.TablePlace
}

// enter: a glyph of cell (or of a table nested in it) printed in the shipped row; the row's own text before it joins it.
func (r *rowCells) enter(shipped rowCopy, cell int64) {
	if run := r.open[shipped]; run != nil {
		run.next = cell
		delete(r.open, shipped)
	}
	r.last[shipped] = cell
	for _, waiting := range r.pending[shipped] {
		inserted := r.places[waiting]
		inserted.Cell = cell
		r.places[waiting] = inserted
	}
	delete(r.pending, shipped)
}

// print adds a glyph of the row's own to the run of such text that is open in the shipped row.
func (r *rowCells) print(shipped rowCopy, row *printtree.Entity, ref slotRef, text string) {
	run := r.open[shipped]
	if run == nil {
		run = &textRun{row: row, before: r.last[shipped]}
		r.open[shipped] = run
		r.runs = append(r.runs, run)
	}
	run.refs, run.texts = append(run.refs, ref), append(run.texts, text)
}

// nearest walks the box chain up from a glyph's box entity to the nearest cell, row or table; a note ends it.
func nearest(tree *printtree.Tree, box int64) (container, bool) {
	for _, entity := range tree.Chain(box) {
		switch entity.Type {
		case "note":
			return container{}, false
		case "cell", "row", "table":
			return container{entity.Type, entity}, true
		}
	}
	return container{}, false
}

// Treed reports whether the membership was read from a print tree and a glyph map.
func (m *Membership) Treed() bool { return m != nil && m.treed }

// Place is a flow item's place on a page; false when no glyph of it shipped in a table there.
func (m *Membership) Place(owner, slot, page int64) (areas.TablePlace, bool) {
	if m == nil {
		return areas.TablePlace{}, false
	}
	place, ok := m.places[slotRef{owner, slot, page}]
	return place, ok
}

// infoInt is an entity's integer info field (0: none).
func infoInt(entity *printtree.Entity, name string) int64 {
	switch value := entity.Info[name].(type) {
	case float64:
		return int64(value)
	case int64:
		return value
	case int:
		return int64(value)
	}
	return 0
}

// Area is the tables area as the reading pass plugs it in (docs/decisions/200-print-tree.md, "How an area plugs
// in"): the membership read from the print tree, and the projections that make the tables grids.
type Area struct {
	*Membership
}

// ReadMembership reads the print tree and, for a rich table, the glyph map.
func ReadMembership(hasRich bool, tree []printtree.Entity, glyphs printtree.Glyphs) (*Area, error) {
	var leaves []printtree.Leaf
	if len(tree) > 0 && glyphs != nil && hasRich {
		read, err := glyphs()
		if err != nil {
			if artifact, ok := errors.AsType[printtree.GlyphArtifactError](err); ok {
				return nil, artifact.Err
			}
			return nil, stagefail.Failure{Message: fmt.Sprintf("Invalid glyph map: %v", err)}
		}
		leaves = read
	}
	return &Area{NewMembership(tree, leaves)}, nil
}
