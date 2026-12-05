package reading

func (e *Evidence) projectNotesAndTables() error {
	if e.notes != nil {
		var err error
		e.noteReport, e.blocks, err = e.notes.project(e.blocks)
		if err != nil {
			return err
		}
		e.diagnostics = append(e.diagnostics, e.noteReport.Diagnostics...)
		if err := e.readStructure(); err != nil {
			return err
		}
	}
	rich, err := e.projectTables()
	if err != nil {
		return err
	}
	if err := e.resolveProjectedTargets(); err != nil {
		return err
	}
	if rich {
		if e.notes != nil {
			relocateCallsites(&e.noteReport.result, e.blocks)
		}
		return e.readStructure()
	}
	return nil
}
