package pipeline

import (
	"github.com/sarielhp/relatex/internal/area/floats"
	"github.com/sarielhp/relatex/internal/area/formulas"
	"github.com/sarielhp/relatex/internal/area/headings"
	"github.com/sarielhp/relatex/internal/area/lists"
	"github.com/sarielhp/relatex/internal/area/tables"
	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// pluggedAreas is the one list of construct areas a conversion runs with (the area reader registry,
// docs/decisions/200-print-tree.md "How an area plugs in"). Each entry is a periphery package's hook; the kernel's
// passes call it at a fixed point: Floats when the reading starts and when the document is built, Notes when the
// reading starts and, through its Project step, once the references resolve, Tables when the reading's report starts
// and, through its Project steps, once the notes are projected, Formulas, Lists and Headings when the reading
// starts. WordInks is the page writer's rule for the words it joins, asked when the document's inks are recorded. A new area adds its line here.
func pluggedAreas() reading.Areas {
	return reading.Areas{
		Floats:   areas.FloatsHook(floats.New),
		Notes:    notes.NewTyped,
		Tables:   tables.ReadMembership,
		Formulas: func(e []printtree.Entity, b map[int64]int64) areas.Formulas { return formulas.New(e, b) },
		Lists:    func(e []printtree.Entity, b map[int64]int64) areas.Lists { return lists.New(e, b) },
		Headings: func(e []printtree.Entity) areas.Headings { return headings.New(e) },
		WordInks: mathexport.OneInkPerToken,
	}
}
