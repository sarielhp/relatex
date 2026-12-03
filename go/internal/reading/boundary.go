package reading

import (
	"github.com/sarielhp/relatex/internal/area/tables"
	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/printtree"
)

// Areas is the reading pass's area reader registry (docs/decisions/200-print-tree.md, "How an area plugs in"): one
// hook per construct area, nil when that area is not plugged in.
type Areas struct {
	Floats   areas.FloatsReader
	Notes    NotesReader
	Tables   TablesReader
	Formulas areas.FormulasReader
	Lists    areas.ListsReader
	Headings areas.HeadingsReader
}

// ReadFloats reads float membership using the stream's context boxes.
func (a Areas) ReadFloats(tree []printtree.Entity, contextBoxes map[int64]int64) areas.Floats {
	return readFloatsTyped(a.Floats, tree, contextBoxes)
}

// TablesReader builds table membership from the pass's rich-table evidence and print tree.
type TablesReader func(bool, []printtree.Entity, printtree.Glyphs) (*tables.Area, error)

// NotesReader builds a pass's notes area from decoded stream data and print-tree entities.
type NotesReader func(notes.StreamData, []printtree.Entity) (*notes.Notes, error)

// bindAreas connects the notes and tables projections.
func (e *Evidence) bindAreas(plugged Areas) error {
	records := e.input.records
	if e.input.Header.Notes01 && plugged.Notes != nil {
		data, err := notes.DecodeStreamData(records)
		if err != nil {
			return err
		}
		area, err := plugged.Notes(data, e.tree)
		if err != nil {
			return noteError(err)
		}
		e.notes = &readingNotes{area: area, callOwners: map[*Span]int64{}}
	}
	e.tablesReader = plugged.Tables
	return nil
}
