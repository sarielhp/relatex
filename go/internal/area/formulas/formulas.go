// Package formulas is the formulas area: where TeX set each formula and each printed line of a display, read from
// the print tree (decision 200, plan step E2 "formulas and their continuation") and plugged into the kernel's passes
// through the area registry (areas.Formulas, wired in go/internal/pipeline/areas.go).
//
// The collector opens a formula entity for every math list TeX converts (at math shift) and one for every row it
// places at shipout (an align/gather/eqnarray row, a multline: info.native_row), under the display entity of its
// environment (info.context, info.environment; \[...\] and $$...$$ open a display of their own). A placed formula
// holds one line entity per printed line (info.line, info.row, info.tag). Trial formulas (amsmath's measuring pass,
// info.trial) never ship and place nothing.
package formulas

import (
	"slices"
	"sort"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
)

// maxChain bounds a box chain walk (the collector's own limit on nested contexts is 64).
const maxChain = 256

// Formulas is the formula membership of one pass.
type Formulas struct {
	entities map[int64]*printtree.Entity
	places   map[int64]*areas.FormulaPlace // TeX formula id -> place
	rows     map[int64][]int64             // display context -> the formulas holding its lines, by entity
	// formulaChildren: how many formula entities each entity holds directly (an IEEEeqnarray's
	// display math entity holds one formula per cell).
	formulaChildren map[int64]int64
	// byContext: the entity that carries each context (the first opened, by id, a list item's or bibitem's label box
	// excepted); contextBoxes: each context record's box entity in force when it opened.
	byContext    map[int64]*printtree.Entity
	contextBoxes map[int64]int64
}

// New reads the formula places of a pass's entities; contextBoxes is each context record's box_entity.
func New(entities []printtree.Entity, contextBoxes map[int64]int64) *Formulas {
	f := &Formulas{entities: map[int64]*printtree.Entity{}, places: map[int64]*areas.FormulaPlace{}, rows: map[int64][]int64{},
		formulaChildren: map[int64]int64{},
		byContext:       map[int64]*printtree.Entity{}, contextBoxes: contextBoxes}
	for i := range entities {
		f.entities[entities[i].ID] = &entities[i]
		if entities[i].Type == "formula" {
			f.formulaChildren[entities[i].Parent]++
		}
	}
	f.readContexts()
	byEntity := f.readPlaces()
	f.readLines(byEntity)
	f.readRows()
	return f
}

// readContexts records the entity that carries each context (the first opened, by id).
func (f *Formulas) readContexts() {
	for _, id := range f.sortedIDs() {
		e := f.entities[id]
		if context := e.Context(); context != 0 && f.byContext[context] == nil && !carriesContextAsUser(e) {
			f.byContext[context] = e
		}
	}
}

// readPlaces records the place of each shipped formula entity, keyed by its formula.
func (f *Formulas) readPlaces() map[int64]*areas.FormulaPlace {
	byEntity := map[int64]*areas.FormulaPlace{}
	for _, id := range f.sortedIDs() {
		e := f.entities[id]
		if e.Type != "formula" || infoBool(e.Info, "trial") {
			continue
		}
		formula := infoInt(e.Info, "formula")
		if _, seen := f.places[formula]; seen || formula == 0 {
			continue
		}
		place := &areas.FormulaPlace{Formula: formula, Entity: e.ID}
		if display := f.nearest(e.Parent, "display"); display != nil {
			place.Display, place.DisplayContext = display.ID, display.Context()
			place.Environment, _ = display.Info["environment"].(string)
		}
		// An IEEEeqnarray cell: the formula's own entity is a direct child of the display's math
		// entity, one of several formulas there (its cells), where a shipped display's formula is
		// the math entity's only formula.
		if math := f.entities[e.Parent]; math != nil && math.Type == "math" && place.Display != 0 &&
			math.Parent == place.Display && f.formulaChildren[math.ID] > 1 {
			place.Cells = true
		}
		f.places[formula] = place
		byEntity[e.ID] = place
	}
	return byEntity
}

// readLines adds each line entity to the place of the formula entity holding it.
func (f *Formulas) readLines(byEntity map[int64]*areas.FormulaPlace) {
	for _, id := range f.sortedIDs() {
		e := f.entities[id]
		if place := byEntity[e.Parent]; e.Type == "line" && place != nil {
			place.Lines = append(place.Lines, areas.FormulaLine{Line: infoInt(e.Info, "line"), Row: infoInt(e.Info, "row"),
				Tag: infoString(e.Info, "tag")})
		}
	}
}

// readRows sorts each place's lines and records the places of each display context by entity.
func (f *Formulas) readRows() {
	for _, place := range f.places {
		sort.SliceStable(place.Lines, func(a, b int) bool { return place.Lines[a].Line < place.Lines[b].Line })
		if len(place.Lines) > 0 && place.DisplayContext != 0 {
			f.rows[place.DisplayContext] = append(f.rows[place.DisplayContext], place.Formula)
		}
	}
	for context, formulas := range f.rows {
		sort.Slice(formulas, func(a, b int) bool { return f.places[formulas[a]].Entity < f.places[formulas[b]].Entity })
		f.rows[context] = formulas
	}
}

// carriesContextAsUser: an item's label box (a list item, a \bibitem) records the context its \item ran in, which is that
// of the paragraph or section around the list (a bibliography set after the last paragraph of a section), not a box the
// context was opened with: placing the context by it would put a section's body under a label opened much later.
func carriesContextAsUser(e *printtree.Entity) bool { return e.Type == "label" }

func (f *Formulas) sortedIDs() []int64 {
	ids := make([]int64, 0, len(f.entities))
	for id := range f.entities {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// Treed reports whether the build wrote a print tree (a build without the tree file has no entities).
func (f *Formulas) Treed() bool { return len(f.entities) > 0 }

// Place is the formula's place; false when no shipped formula entity carries it.
func (f *Formulas) Place(formula int64) (areas.FormulaPlace, bool) {
	place, ok := f.places[formula]
	if !ok {
		return areas.FormulaPlace{}, false
	}
	return *place, true
}

// InDisplay are the formulas holding the lines of the display whose collector context is context (its alignment
// rows, a multline's parts), in the order the collector placed them.
func (f *Formulas) InDisplay(context int64) []areas.FormulaPlace {
	var places []areas.FormulaPlace
	for _, formula := range f.rows[context] {
		places = append(places, *f.places[formula])
	}
	return places
}

// Foreign reports whether a flow of the collector context is no part of the formula: neither set inside it (a \text{} or \mbox of
// the formula, a tabular in it: the context's box lies under the formula's display, else under the formula) nor
// around it (the paragraph or float that holds the formula: the context's box lies on the formula's own chain; 0,
// the page's main flow, holds every formula). A float shipped at the top of a page while a formula broken over the
// page break is still open lies on neither chain.
//
// A context is placed by the first entity that carries it (info.context): a box (a float, caption, display, note)
// by itself, a scope (a section, list, theorem, proof) by the box in force when it opened, never by a box opened
// later in it (a proof's or theorem's label box carries their context too); a context no entity carries by the box
// in force when it opened (its record's box_entity). Never by the box a flow was captured in, which is the next
// display's for the part of a paragraph TeX breaks into lines when that display starts.
func (f *Formulas) Foreign(formula, context int64) (foreign, known bool) {
	place, ok := f.places[formula]
	if !ok {
		return false, false
	}
	anchor := place.Entity
	if place.Display != 0 {
		anchor = place.Display
	}
	box := f.contextBox(context)
	if box == 0 || f.under(box, anchor) || f.under(anchor, box) {
		return false, true
	}
	return true, true
}

// contextBox is the box entity that places a collector context (0: the page's main flow).
func (f *Formulas) contextBox(context int64) int64 {
	e := f.byContext[context]
	switch {
	case e == nil:
		return f.contextBoxes[context]
	case e.Class == printtree.ClassScope:
		return e.Parent
	}
	return e.ID
}

// under: ancestor is box or lies on its box chain.
func (f *Formulas) under(box, ancestor int64) bool {
	for depth := 0; box > 0 && depth < maxChain; depth++ {
		if box == ancestor {
			return true
		}
		e := f.entities[box]
		if e == nil {
			return false
		}
		box = e.Parent
	}
	return false
}

// nearest is the entity of the type at or above box on its box chain (nil: none).
func (f *Formulas) nearest(box int64, kind string) *printtree.Entity {
	for depth := 0; box > 0 && depth < maxChain; depth++ {
		e := f.entities[box]
		if e == nil {
			return nil
		}
		if e.Type == kind {
			return e
		}
		box = e.Parent
	}
	return nil
}

func infoInt(info map[string]any, key string) int64 {
	switch value := info[key].(type) {
	case float64:
		return int64(value)
	case int64:
		return value
	case int:
		return int64(value)
	}
	return 0
}

func infoString(info map[string]any, key string) string {
	value, _ := info[key].(string)
	return value
}

func infoBool(info map[string]any, key string) bool {
	value, _ := info[key].(bool)
	return value
}
