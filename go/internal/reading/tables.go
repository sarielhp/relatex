package reading

import (
	"slices"

	"github.com/sarielhp/relatex/internal/area/tables"
)

// projectTables replaces the flat reading of complete tables with grids.
func (e *Evidence) projectTables() (bool, error) {
	if e.tables == nil {
		return false, nil
	}
	places := e.targetCellPlaces()
	classic, err := tables.DecodeClassicStream(e.input.Root, e.input.records)
	if err != nil {
		return false, err
	}
	projection := newTableProjection(e.blocks, e.diagnostics)
	classic.Blocks, classic.Diagnostics = projection.blocks, projection.diagnostics
	flat := tables.ProjectTyped(classic)
	e.blocks = projection.readingBlocks(flat.Blocks)
	e.diagnostics = projection.readingDiagnostics(flat.Diagnostics)

	rich, err := tables.DecodeRichStream(e.input.records)
	if err != nil {
		return false, err
	}
	rich.Root = e.input.Root
	projection = newTableProjection(e.blocks, e.diagnostics)
	rich.Blocks, rich.Diagnostics = projection.blocks, projection.diagnostics
	rich.Origins = projection.tableOrigins(e.origins)
	rich.Targets = tableTargets(e.targets)
	grids, err := tables.ProjectRichChecked(rich)
	if err != nil {
		return false, err
	}
	e.blocks = projection.readingBlocks(grids.Blocks)
	projection.adoptOrigins(grids.Blocks, rich.Origins, e.origins)
	e.diagnostics = projection.readingDiagnostics(grids.Diagnostics)
	moved := map[any]any{}
	for i, target := range grids.Targets {
		if before := e.targets[i].Block; !equalValues(before, target.Block) {
			moved[before] = target.Block
		}
		e.targets[i].Block = target.Block
	}
	e.liftTablesOutOfCode()
	e.bindProjectedCells(grids.Blocks, places)
	e.relocateMathLinks(moved)
	e.nestedMath = append(e.nestedMath, grids.DroppedMath...)
	return grids.Projected, nil
}

// liftTablesOutOfCode puts a table beside the listing its first cell holds. A grid takes the place of the first block it
// folds in, and where that is a line of code the whole table would be one (books/0001: the source of an example in one cell,
// what it prints in the next). A listing that has lines outside its tables keeps them.
func (e *Evidence) liftTablesOutOfCode() {
	contexts := map[any]ContextRecord{}
	for _, context := range e.input.Contexts {
		contexts[context.Entity] = context
	}
	holdsGrid := func(block *Block) bool {
		return slices.ContainsFunc(block.Content, func(span *Span) bool { return span.Type == "table_grid" })
	}
	lines := map[any]bool{}
	for _, block := range e.blocks {
		lines[block.Entity] = lines[block.Entity] || !holdsGrid(block)
	}
	for _, block := range e.blocks {
		if contexts[block.Entity].Role != "code" || lines[block.Entity] || !holdsGrid(block) {
			continue
		}
		for contexts[block.Entity].Role == "code" {
			block.Entity = contexts[block.Entity].Parent
		}
	}
}

// relocateMathLinks follows table targets when projection folds a later reading block into
// the grid's first block. The table projection moves references in its own text spans.
func (e *Evidence) relocateMathLinks(moved map[any]any) {
	if len(moved) == 0 {
		return
	}
	for _, enclosing := range e.enclosingLinks {
		link := enclosing.span.Link
		if link == nil || !link.HasTargetBlock {
			continue
		}
		if block, found := moved[link.TargetBlock]; found {
			link.TargetBlock = block
		}
	}
	for _, entry := range e.mathReferences {
		for _, span := range entry.Content {
			if block, found := moved[span.TargetBlock]; found && span.HasTargetBlock {
				span.TargetBlock = block
			}
		}
	}
}

type tableProjection struct {
	blocks      []*tables.Block
	diagnostics []*tables.Diagnostic
	blockSource map[*tables.Block]*Block
	spanSource  map[*tables.Span]*Span
	diagSource  map[*tables.Diagnostic]*Diagnostic
}

func newTableProjection(blocks []*Block, diagnostics []*Diagnostic) *tableProjection {
	p := &tableProjection{
		blocks: make([]*tables.Block, len(blocks)), diagnostics: make([]*tables.Diagnostic, len(diagnostics)),
		blockSource: make(map[*tables.Block]*Block, len(blocks)), spanSource: map[*tables.Span]*Span{},
		diagSource: make(map[*tables.Diagnostic]*Diagnostic, len(diagnostics)),
	}
	for i, block := range blocks {
		spans := make([]*tables.Span, len(block.Content))
		for j, span := range block.Content {
			spans[j] = tableSpan(span)
			p.spanSource[spans[j]] = span
		}
		entity, hasEntity := block.Entity.(int64)
		projected := &tables.Block{ID: block.ID, HasID: true, Owner: block.Owner, HasOwner: true,
			Entity: entity, HasEntity: hasEntity, Pages: block.Pages, HasPages: true, Content: spans, Display: block.Type == "display_math"}
		p.blocks[i], p.blockSource[projected] = projected, block
	}
	for i, diagnostic := range diagnostics {
		projected := tableDiagnostic(diagnostic)
		p.diagnostics[i], p.diagSource[projected] = projected, diagnostic
	}
	return p
}

func tableSpan(span *Span) *tables.Span {
	if sp := span.tableProjection; sp != nil {
		return sp
	}
	kind := span.Type
	if fields := span.Raw; fields != nil {
		kind, _ = fields["type"].(string)
	}
	if note := span.noteProjection; note != nil {
		kind = note.Type
	}
	snapshot := *span
	out := &tables.Span{Type: kind, ID: span.ID, Text: span.Text, HasText: span.HasText,
		LineBreak: span.LineBreak, HasLineBreak: span.LineBreak, Occurrence: span.Occurrence,
		TargetBlock: span.TargetBlock, HasTargetBlock: span.HasTargetBlock,
		Published: func() map[string]any { return spanToMap(&snapshot) }}
	if span.Style != nil {
		out.HasStyle = true
		out.StyleSizeSP = float64(span.Style.style.SizeSP)
		if size, ok := numberOf(span.Style.raw["size_sp"]); ok {
			out.StyleSizeSP = size
		}
	} else if raw, present := span.Raw["style"]; present {
		out.HasStyle = true
		style, _ := raw.(map[string]any)
		out.StyleSizeSP, _ = numberOf(style["size_sp"])
	}
	return out
}

func tableDiagnostic(d *Diagnostic) *tables.Diagnostic {
	if d.tableDiagnostic != nil {
		return d.tableDiagnostic
	}
	raw := d.Raw
	if raw == nil {
		return &tables.Diagnostic{Code: d.Code, Owner: d.Owner, Slot: d.Slot, Block: d.Block, Page: d.Page,
			Table: d.Table, HasTable: d.HasTable}
	}
	source, _ := raw["source"].(string)
	reason, _ := raw["reason"].(string)
	kind, _ := raw["box_kind"].(string)
	table, hasTable := raw["table"]
	return &tables.Diagnostic{Code: d.Code, Owner: raw["owner"], Slot: raw["slot"], Block: raw["block"], Page: raw["page"],
		Table: table, HasTable: hasTable, Source: source, Reason: reason, BoxKind: kind, Raw: raw,
		Width: raw["width"], Height: raw["height"], Depth: raw["depth"], BoxHeight: raw["box_height"], BoxDepth: raw["box_depth"]}
}

func tableTargets(targets []*Target) []*tables.Target {
	out := make([]*tables.Target, len(targets))
	for i, target := range targets {
		out[i] = &tables.Target{Block: target.Block}
	}
	return out
}

func (p *tableProjection) tableOrigins(origins map[*Span]*SpanOrigin) map[*tables.Span]*tables.SpanOrigin {
	out := map[*tables.Span]*tables.SpanOrigin{}
	for projected, span := range p.spanSource {
		if origin := origins[span]; origin != nil {
			out[projected] = &tables.SpanOrigin{Table: origin.Table, HasTable: origin.HasTable, Cell: origin.Cell,
				HasCell: origin.HasCell, Copy: origin.Copy, HasCopy: origin.HasCopy, ParagraphStart: origin.ParagraphStart,
				CaptionStart: origin.CaptionStart, HasCaptionStart: origin.HasCaptionStart, LineIndentSP: origin.LineIndentSP,
				HasLineIndent: origin.HasLineIndent}
		}
	}
	return out
}

func (p *tableProjection) readingBlocks(blocks []*tables.Block) []*Block {
	out := make([]*Block, len(blocks))
	for i, projected := range blocks {
		block := p.blockSource[projected]
		content := make([]*Span, len(projected.Content))
		for j, sp := range projected.Content {
			span := p.spanSource[sp]
			if span == nil {
				span = &Span{Type: sp.Type, Text: sp.Text, HasText: sp.HasText, Occurrence: sp.Occurrence, tableProjection: sp}
			}
			span.ID = sp.ID
			span.TargetBlock, span.HasTargetBlock = sp.TargetBlock, sp.HasTargetBlock
			p.spanSource[sp] = span
			content[j] = span
		}
		block.Content = separateTables(content)
		out[i] = block
	}
	return out
}

// separateTables keeps two tables set one beside the other in one block apart: each grid is a
// block-level structure of its own, and the text of the one must not join the text of the other
// into a word (books/0004's two algorithm boxes under one \hfill: "end" ends the first, "FastCut"
// opens the second). A line break between them says what the PDF shows, a boundary.
func separateTables(content []*Span) []*Span {
	separated := make([]*Span, 0, len(content)+1)
	for index, span := range content {
		if index > 0 && span.Type == "table_grid" && content[index-1].Type == "table_grid" {
			separated = append(separated, lineBreak())
		}
		separated = append(separated, span)
	}
	return separated
}

func (p *tableProjection) adoptOrigins(blocks []*tables.Block, origins map[*tables.Span]*tables.SpanOrigin, out map[*Span]*SpanOrigin) {
	for _, block := range blocks {
		for _, span := range block.Content {
			origin := origins[span]
			if origin == nil {
				continue
			}
			copyIndex, _ := origin.Copy.(int64)
			out[p.spanSource[span]] = &SpanOrigin{Table: origin.Table, HasTable: origin.HasTable, Cell: origin.Cell,
				HasCell: origin.HasCell, Copy: copyIndex, HasCopy: origin.HasCopy, ParagraphStart: origin.ParagraphStart,
				CaptionStart: origin.CaptionStart, HasCaptionStart: origin.HasCaptionStart, LineIndentSP: origin.LineIndentSP,
				HasLineIndent: origin.HasLineIndent}
		}
	}
}

func (p *tableProjection) readingDiagnostics(diags []*tables.Diagnostic) []*Diagnostic {
	out := make([]*Diagnostic, len(diags))
	for i, diagnostic := range diags {
		reading := p.diagSource[diagnostic]
		if reading == nil {
			reading = &Diagnostic{Code: diagnostic.Code, tableDiagnostic: diagnostic}
		}
		out[i] = reading
	}
	return out
}
