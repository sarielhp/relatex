package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// Two grids projected into one block are separate structures: a line break keeps their text apart
// (books/0004's two algorithm boxes under one \hfill: "end" then "FastCut").
func TestAdjacentTableGridsInOneBlockReadWithALineBreak(t *testing.T) {
	grid := func() map[string]any {
		return map[string]any{"schema_version": tablemodel.Version, "cells": []any{}}
	}
	source := &Block{ID: "b1", Content: []*Span{
		decodeSpanMap(map[string]any{"type": "table_grid", "grid": grid()}),
		decodeSpanMap(map[string]any{"type": "table_grid", "grid": grid()}),
	}}
	projection := newTableProjection([]*Block{source}, nil)
	blocks := projection.readingBlocks(projection.blocks)
	if len(blocks) != 1 {
		t.Fatalf("blocks = %d, want 1", len(blocks))
	}
	content := blocks[0].Content
	if len(content) != 3 {
		t.Fatalf("content spans = %d, want 3", len(content))
	}
	if content[1].Type != "text" || !content[1].LineBreak {
		t.Fatalf("separator = %+v, want a line break", content[1])
	}
}

func TestAdjacentTableGridsMeetAtALineBreak(t *testing.T) {
	first := &Span{Type: "table_grid"}
	second := &Span{Type: "table_grid"}
	content := separateTables([]*Span{first, second})
	if len(content) != 3 {
		t.Fatalf("content spans = %d, want 3", len(content))
	}
	brk := content[1]
	if brk.Type != "text" || brk.Text != " " || !brk.HasText || !brk.LineBreak {
		t.Fatalf("separator = %+v, want a line-break space", brk)
	}
	if content[0] != first || content[2] != second {
		t.Fatalf("grids moved: %+v", content)
	}
}

func TestASingleTableGridKeepsNoSeparator(t *testing.T) {
	grid := &Span{Type: "table_grid"}
	text := &Span{Type: "text", Text: "x", HasText: true}
	content := separateTables([]*Span{text, grid})
	if len(content) != 2 || content[0] != text || content[1] != grid {
		t.Fatalf("content = %+v, want the spans unchanged", content)
	}
}
