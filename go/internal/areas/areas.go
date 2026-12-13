// Package areas is the kernel side of the area reader registry (plans/architecture-plan-merged-2026-11-24.md §3,
// docs/decisions/200-print-tree.md "How an area plugs in"): the construct questions the kernel's passes ask, typed,
// and the empty answers they get when no area is plugged in. An area (a periphery package such as area/floats)
// answers them; it imports the kernel, never the reverse, and the orchestration layer's wiring file
// (go/internal/pipeline/areas.go) names the areas a conversion runs with. The hooks that exchange records
// (reading.Areas) live with the reading pass until its blocks are typed.
package areas

import "github.com/sarielhp/relatex/internal/printtree"

// Floats answers which float a collector context was set in. Every key is a collector context id.
type Floats interface {
	// Treed: the build wrote a print tree.
	Treed() bool
	// IsFloat: the context is a float environment's own.
	IsFloat(context int64) bool
	// FloatOf is the float a context was set in, itself left out (0: none), and whether the area places it.
	FloatOf(context int64) (int64, bool)
	// DisplayFloat is the float a display environment's context was set in (0: none), and whether it is known.
	DisplayFloat(context int64) (int64, bool)
	// MemberFloat is the float a structure set directly in a float's body joins (0, false: no direct member).
	MemberFloat(context int64) (int64, bool)
	// Members are the float's direct members' contexts, ascending.
	Members(float int64) []int64
}

// FloatsReader builds a pass's float membership from its print-tree entities and each context record's box entity.
type FloatsReader func(entities []printtree.Entity, contextBoxes map[int64]int64) Floats

// FloatsHook adapts an area's constructor, whatever concrete type it returns, to a FloatsReader.
func FloatsHook[F Floats](build func([]printtree.Entity, map[int64]int64) F) FloatsReader {
	return func(entities []printtree.Entity, contextBoxes map[int64]int64) Floats {
		return build(entities, contextBoxes)
	}
}

// NoFloats is the answer without a floats area: nothing is a float, no context is placed.
type NoFloats struct{}

// Treed is false: no tree is read.
func (NoFloats) Treed() bool { return false }

// IsFloat is false.
func (NoFloats) IsFloat(int64) bool { return false }

// FloatOf places no context.
func (NoFloats) FloatOf(int64) (int64, bool) { return 0, false }

// DisplayFloat knows no display.
func (NoFloats) DisplayFloat(int64) (int64, bool) { return 0, false }

// MemberFloat finds no member.
func (NoFloats) MemberFloat(int64) (int64, bool) { return 0, false }

// Members is empty.
func (NoFloats) Members(int64) []int64 { return nil }

// TablePlace is where a flow item of a table was set: the table and the cell (rich serials, the collector's table and
// cell numbers; Cell 0 is the table's own text, a \noalign line) and the copy ordinal of its glyphs (a longtable head
// repeated on a later page is copy 1, 2, ...).
type TablePlace struct {
	Table, Cell, Copy int64
	// Inserted: the row's own text, set by the column template beside its cells (an `@{...}` or `!{...}` insertion);
	// Cell is the cell whose alignment entry holds it.
	Inserted bool
}

// Tables answers where each flow item of a table was set, keyed by its flow owner, its slot and the page it shipped
// on (a repeated longtable head ships the same owner and slot on every page).
type Tables interface {
	// Treed: the build wrote a print tree and a glyph map.
	Treed() bool
	// Place is the item's place; false for an item that printed no glyph in a table.
	Place(owner, slot, page int64) (TablePlace, bool)
}

// NoTables is the answer without a print tree: no item is placed.
type NoTables struct{}

// Treed is false.
func (NoTables) Treed() bool { return false }

// Place places nothing.
func (NoTables) Place(int64, int64, int64) (TablePlace, bool) { return TablePlace{}, false }

// FormulaLine is one printed line of a formula the collector placed at shipout (an alignment row, a multline line).
type FormulaLine struct {
	// Line counts the formula's lines from 1; Row is the display's row it prints (0: unknown).
	Line, Row int64
	// Tag is the tag text TeX set on the line ("" for none).
	Tag string
}

// FormulaPlace is where TeX set a formula: its entity, the display it was set in (0: none; DisplayContext is that
// display's collector context, Environment its environment) and the lines it prints.
type FormulaPlace struct {
	Formula, Entity, Display, DisplayContext int64
	Environment                              string
	Lines                                    []FormulaLine
	// Cells: the formula is one cell of a display TeX set as several inline formulas (an
	// IEEEeqnarray's cells, each $\displaystyle...$ in its \halign): its entity is a direct
	// child of the display's math entity, beside sibling formulas.
	Cells bool
}

// LastRow is the last display row the formula prints (0 without lines).
func (p FormulaPlace) LastRow() int64 {
	var last int64
	for _, line := range p.Lines {
		last = max(last, line.Row)
	}
	return last
}

// Formulas answers where TeX set each formula (by TeX's formula id) and which flows belong to it.
type Formulas interface {
	// Treed: the build wrote a print tree.
	Treed() bool
	// Place is the formula's place; false when the tree holds no shipped entity for it.
	Place(formula int64) (FormulaPlace, bool)
	// InDisplay are the placed formulas set in the display of the collector context, in the order TeX opened them.
	InDisplay(context int64) []FormulaPlace
	// Foreign: a flow of the collector context is no part of the formula (neither set inside it nor around it);
	// known is false when the tree does not place the formula.
	Foreign(formula, context int64) (foreign, known bool)
}

// FormulasReader builds a pass's formula places from its print-tree entities and each context record's box entity.
type FormulasReader func(entities []printtree.Entity, contextBoxes map[int64]int64) Formulas

// NoFormulas is the answer without a print tree: no formula is placed.
type NoFormulas struct{}

// Treed is false.
func (NoFormulas) Treed() bool { return false }

// Place places nothing.
func (NoFormulas) Place(int64) (FormulaPlace, bool) { return FormulaPlace{}, false }

// InDisplay is empty.
func (NoFormulas) InDisplay(int64) []FormulaPlace { return nil }

// Foreign knows nothing.
func (NoFormulas) Foreign(int64, int64) (bool, bool) { return false, false }

// Lists answers where TeX set each list, by its collector context.
type Lists interface {
	// Treed: the build wrote a print tree.
	Treed() bool
	// DrawnIn is the picture (the collector's picture number) the list was set inside; false outside every picture
	// or when the tree holds no such list.
	DrawnIn(context int64) (int64, bool)
}

// ListsReader builds a pass's lists from its print-tree entities and each context record's box entity.
type ListsReader func(entities []printtree.Entity, contextBoxes map[int64]int64) Lists

// NoLists is the answer without a print tree: no list is placed.
type NoLists struct{}

// Treed is false.
func (NoLists) Treed() bool { return false }

// DrawnIn places no list in a picture.
func (NoLists) DrawnIn(int64) (int64, bool) { return 0, false }

// HeadingPlace is a heading whose title the print tree holds: its collector context (the entity of its heading record of type context), the
// section scope it heads and its title entity.
type HeadingPlace struct {
	Context, Section, Title int64
	// Counter is the section scope's counter (section, subsection, chapter, ...); RunIn: the title runs into its paragraph.
	Counter string
	RunIn   bool
}

// Headings answers where TeX set each heading's title, by its collector context.
type Headings interface {
	// Treed: the build wrote a print tree.
	Treed() bool
	// Heading is the heading of a heading context; false when the tree holds no title for it.
	Heading(context int64) (HeadingPlace, bool)
}

// HeadingsReader builds a pass's headings from its print-tree entities.
type HeadingsReader func(entities []printtree.Entity) Headings

// NoHeadings is the answer without a print tree: no heading is placed.
type NoHeadings struct{}

// Treed is false.
func (NoHeadings) Treed() bool { return false }

// Heading places nothing.
func (NoHeadings) Heading(int64) (HeadingPlace, bool) { return HeadingPlace{}, false }

// OrNone is floats, or NoFloats when floats is nil.
func OrNone(floats Floats) Floats {
	if floats == nil {
		return NoFloats{}
	}
	return floats
}
