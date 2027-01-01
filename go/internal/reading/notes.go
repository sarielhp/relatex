package reading

import (
	"errors"
	"slices"

	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/stagefail"
)

type readingNotes struct {
	area       *notes.Notes
	callOwners map[*Span]int64
}

func noteError(err error) error {
	var lookup notes.LookupError
	return stagefail.Failure{Message: err.Error(), Lookup: errors.As(err, &lookup)}
}

func (a *readingNotes) CallOwner(span *Span, owner int64) {
	a.callOwners[span] = owner
}

func (a *readingNotes) NoteForOwner(owner *FlowCandidate) (int64, bool) {
	var entity int64
	if !owner.HasBox {
		entity = asInt(owner.Entity)
	}
	return a.area.NoteOfOwner(notes.OwnerRec{Entity: entity, BoxEntity: owner.BoxEntity, HasBox: owner.HasBox})
}

func (a *readingNotes) MainContext(entity int64, role string) (string, bool) {
	if _, inNote := a.area.NoteOfContext(entity); inNote {
		return "", false
	}
	if a.area.IsUntreedContext(entity) {
		return "paragraph", true
	}
	return role, true
}

func (a *readingNotes) project(blocks []*Block) (*NotesReport, []*Block, error) {
	report := &NotesReport{blocks: slices.Clone(blocks)}
	inputs, err := a.inputs(blocks, &report.styles)
	if err != nil {
		return nil, nil, err
	}
	report.result, err = a.area.ProjectTyped(inputs)
	if err != nil {
		return nil, nil, noteError(err)
	}
	mainBlocks := a.area.MainBlocksTyped()
	main := make([]*Block, len(mainBlocks))
	for i, block := range mainBlocks {
		main[i] = report.applyBlock(block, true)
	}
	for _, note := range report.result.Notes {
		readingBlocks := make([]*Block, len(note.Blocks))
		for i, block := range note.Blocks {
			readingBlocks[i] = report.applyBlock(block, false)
		}
		report.NoteBlocks = append(report.NoteBlocks, readingBlocks)
	}
	for _, diagnostic := range report.result.Diagnostics {
		report.Diagnostics = append(report.Diagnostics, &Diagnostic{Code: diagnostic.Code, noteDiagnostic: &diagnostic})
	}
	return report, main, nil
}

func (a *readingNotes) inputs(blocks []*Block, styles *notes.StyleRecords) ([]*notes.Block, error) {
	inputs := make([]*notes.Block, len(blocks))
	styleRefs := map[*StyleValue]notes.StyleRef{}
	for i, block := range blocks {
		spans := make([]*notes.Span, len(block.Content))
		for j, span := range block.Content {
			spans[j] = noteSpan(span, styles, styleRefs)
			spans[j].CallOwner, spans[j].HasCallOwner = a.callOwners[span]
		}
		entity, ok := block.Entity.(int64)
		if !ok {
			return nil, fieldTypeError(block.Entity, "an integer")
		}
		owner, hasOwner := block.Owner.(int64)
		inputs[i] = &notes.Block{ID: block.ID, Type: block.Type, Entity: entity, Owner: owner, HasOwner: hasOwner, Content: spans}
	}
	return inputs, nil
}

func noteSpan(span *Span, styles *notes.StyleRecords, refs map[*StyleValue]notes.StyleRef) *notes.Span {
	result := &notes.Span{Type: span.Type, Text: span.Text}
	if span.Style != nil {
		ref, known := refs[span.Style]
		if !known {
			ref = styles.Intern(span.Style.record())
			refs[span.Style] = ref
		}
		result.Style, result.HasStyle = ref, true
	} else if raw, hasStyle := span.Raw["style"]; hasStyle {
		result.Style, result.HasStyle = styles.Intern(raw), true
	}
	result.Note, result.HasNote = span.Note.(int64)
	result.Mark, result.HasMark = span.Mark.(int64)
	result.Formula, _ = span.Formula.(int64)
	result.Occurrence, result.HasOccurrence = span.Occurrence.(string)
	return result
}

func (r *NotesReport) applyBlock(block *notes.Block, main bool) *Block {
	original := r.blocks[block.InputIndex()]
	content := make([]*Span, len(block.Content))
	for i, projected := range block.Content {
		span := original.Content[projected.InputIndex()]
		content[i] = span
		if main {
			span.noteProjection = projected
			switch {
			case projected.ReplacedWithText:
				span.ID = ""
				span.TargetBlock, span.HasTargetBlock = nil, false
				if span.Type == "note_reference" && !span.HasScript {
					span.Script, span.HasScript = "super", true
				}
			case projected.LinkedTyped || projected.Type == "note_reference" && projected.ID != "":
				span.ID = projected.ID
				span.TargetBlock, span.HasTargetBlock = projected.TargetBlock, projected.TargetBlock != ""
			}
		}
	}
	original.Content = content
	return original
}

func (r *NotesReport) blockRecord(block *notes.Block) map[string]any {
	original := r.blocks[block.InputIndex()]
	content := make([]any, len(original.Content))
	for i, span := range original.Content {
		fields := spanToMap(span)
		notes.ApplySpanRecord(fields, block.Content[i])
		content[i] = fields
	}
	return blockToMap(original, content)
}

func relocateCallsites(report *notes.Report, blocks []*Block) {
	owners := map[string]string{}
	for _, block := range blocks {
		content := make([]any, len(block.Content))
		for i, span := range block.Content {
			content[i] = spanToMap(span)
		}
		for _, span := range inline.Deep(content) {
			if id, ok := span["id"].(string); ok && span["type"] == "note_reference" {
				owners[id] = block.ID
			}
		}
	}
	for _, note := range report.Notes {
		for i, call := range note.Callsites {
			if owner, found := owners[call.ID]; found {
				note.Callsites[i].Block = owner
			}
		}
	}
}
