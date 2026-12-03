package reading

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/structure"
)

func (e *Evidence) readStructure() error {
	if len(e.input.records) == 0 {
		return failure("missing collector header for retained reading")
	}
	if e.input.structureErr != nil {
		return e.input.structureErr
	}
	input := e.input.structure
	if input.Protocol != "0.6" {
		return nil
	}
	if e.notes != nil {
		contexts := make([]structure.ContextRecord, 0, len(input.Contexts))
		for _, context := range input.Contexts {
			if context.EntityError != nil {
				return context.EntityError
			}
			if role, main := e.notes.MainContext(context.Entity, context.Role); main {
				context.Role = role
				contexts = append(contexts, context)
			}
		}
		input.Contexts = contexts
	}
	blocks := make([]structure.BlockInput, len(e.blocks))
	for i, block := range e.blocks {
		entity, ok := block.Entity.(int64)
		if !ok {
			return fieldTypeError(block.Entity, "an integer")
		}
		blocks[i] = structure.BlockInput{ID: block.ID, Entity: entity, Type: block.Type}
	}
	result, err := structure.BuildReport(input, e.floatTree, blocks)
	if err != nil {
		return stagefail.Failure{Message: err.Error()}
	}
	e.structure = &result
	return nil
}
