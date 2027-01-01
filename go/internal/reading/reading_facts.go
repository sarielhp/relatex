package reading

import (
	"slices"

	"github.com/sarielhp/relatex/internal/omap"
)

func (e *Evidence) initMaps(input *StreamInput) error {
	e.parents = map[any]any{}
	e.floats = map[any]bool{}
	bodies, err := floatBodies(input, e.floatTree)
	if err != nil {
		return err
	}
	e.bodies = bodies
	e.rulePaint = map[ruleKey][][]any{}
	e.textPaint = map[ruleKey]string{}
	e.textLanguage = map[ruleKey]string{}
	e.mathSpace = map[ruleKey]string{}
	e.paragraphStarts = map[ruleKey]lineStart{}
	e.captionEntities = map[any]bool{}
	e.paragraphNext = map[ruleKey]any{}
	e.rowIndents = map[ruleKey]int64{}
	for _, ctx := range input.Contexts {
		e.parents[ctx.Entity] = ctx.Parent
	}
	for _, row := range input.FlowRows {
		e.rowIndents[ruleKey{row.Owner, row.Slot}] = row.Indent
	}
	for _, fact := range input.SlotFacts {
		if fact.Type == "forced_line" && fact.HasSlot && e.paragraphStarts[ruleKey{fact.Owner, fact.Slot}] == noLine {
			e.paragraphStarts[ruleKey{fact.Owner, fact.Slot}] = forcedLine
		}
		if fact.Type == "paragraph_boundary" && fact.HasSlot {
			e.paragraphStarts[ruleKey{fact.Owner, fact.Slot}] = paragraphLine
			e.paragraphNext[ruleKey{fact.Owner, fact.Slot}] = fact.NextOwner
		}
	}
	e.initDiagnostics(input.Diagnostics)
	e.origins = map[*Span]*SpanOrigin{}
	e.blocks = []*Block{}
	e.ownerProgress = omap.New[any, int64]()
	e.ownerUses = map[any]int64{}
	e.targets = []*Target{}
	e.lastOwners = map[partition]any{}
	e.lastBlocks = map[partition]*Block{}
	e.lastKeys = map[partition]blockKey{}
	return nil
}

func (e *Evidence) initDiagnostics(records []*DiagnosticRecord) {
	e.diagnostics = []*Diagnostic{}
	for _, row := range records {
		if row.Code == "caption_context" && row.Numbered == true {
			e.captionEntities[row.Entity] = true
		}
		e.recordFloatContext(row)
		switch row.Code {
		case "text_paint":
			e.recordTextPaint(row)
		case "math_space":
			e.mathSpace[ruleKey{row.Owner, row.Slot}] = row.Space
		case "text_language":
			e.recordTextLanguage(row)
		case "rule_paint":
			name := ruleKey{row.Owner, row.Slot}
			e.rulePaint[name] = append(e.rulePaint[name],
				[]any{row.Width, row.Height, row.Depth, row.RawColor, row.MarginLeft, row.MarginRight})
		}
		if slices.Contains(keptDiagnostics, row.Code) {
			e.diagnostics = append(e.diagnostics, decodeReadingDiagnostic(row.Raw, row.Code))
		}
	}
}

func (e *Evidence) retainedMathNodes() []nodeKey {
	nodes := []nodeKey{}
	for _, record := range e.input.MathOccurrences {
		for position := record.First; position <= record.Last; position++ {
			nodes = append(nodes, nodeKey{record.Formula, record.Fragment, position})
		}
	}
	return nodes
}
