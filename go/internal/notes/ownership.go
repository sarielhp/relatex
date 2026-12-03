package notes

import (
	"slices"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/printtree"
)

func cloneStream(data StreamData) StreamData {
	data.Contexts = slices.Clone(data.Contexts)
	data.Owners = slices.Clone(data.Owners)
	data.Labels = slices.Clone(data.Labels)
	data.Maths = slices.Clone(data.Maths)
	data.FloatDiagnostics = slices.Clone(data.FloatDiagnostics)
	data.Frames = slices.Clone(data.Frames)
	data.Parts = slices.Clone(data.Parts)
	data.Marks = slices.Clone(data.Marks)
	for i := range data.Marks {
		data.Marks[i].Printed = clonePrinted(data.Marks[i].Printed)
	}
	data.Bodies = slices.Clone(data.Bodies)
	for i := range data.Bodies {
		data.Bodies[i].Marks = slices.Clone(data.Bodies[i].Marks)
		data.Bodies[i].Printed = clonePrinted(data.Bodies[i].Printed)
	}
	return data
}

func clonePrinted(printed *evidence.Printed) *evidence.Printed {
	if printed == nil {
		return nil
	}
	value := *printed
	return &value
}

func cloneTree(tree []printtree.Entity) []printtree.Entity {
	result := slices.Clone(tree)
	for i := range result {
		result[i].Info = copyJSONObject(result[i].Info)
	}
	return result
}

// InputIndex returns the position of this projected block in the input.
func (b *Block) InputIndex() int { return b.inputIndex }

// InputIndex returns the position of this projected span in its input block.
func (s *Span) InputIndex() int { return s.inputIndex }

func (n *Notes) copyBlocks(input []*Block) ([]*Block, map[*Span]int64) {
	blocks := slices.Clone(input)
	callOwners := make(map[*Span]int64, len(n.callOwners))
	for index, block := range input {
		if block == nil {
			continue
		}
		copied := *block
		copied.inputIndex = index
		copied.Content = slices.Clone(block.Content)
		for i, span := range block.Content {
			if span == nil {
				continue
			}
			part := *span
			part.inputIndex = i
			if owner, registered := n.callOwners[span]; registered {
				callOwners[&part] = owner
			}
			copied.Content[i] = &part
		}
		blocks[index] = &copied
	}
	return blocks, callOwners
}
