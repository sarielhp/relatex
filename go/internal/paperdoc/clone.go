package paperdoc

import (
	"slices"

	"github.com/sarielhp/relatex/internal/fontmodel"
)

func clonePtr[T any](value *T) *T {
	if value == nil {
		return nil
	}
	return new(*value)
}

func cloneRecord(record map[string]any) map[string]any {
	cloned := fontmodel.CloneValue(record)
	result, isMap := cloned.(map[string]any)
	if !isMap {
		fail("expected a cloned object, got %T", cloned)
	}
	return result
}

func cloneValue(value any) any {
	return fontmodel.CloneValue(value)
}

func keepField(extra *map[string]any, key string, value any) {
	if *extra == nil {
		*extra = make(map[string]any)
	}
	(*extra)[key] = cloneValue(value)
}

func (s *Semantics) clone() *Semantics {
	return &Semantics{Kind: clonePtr(s.Kind), Environment: clonePtr(s.Environment), Counter: clonePtr(s.Counter), BeamerBlock: clonePtr(s.BeamerBlock),
		Title: clonePtr(s.Title), PrintedHead: clonePtr(s.PrintedHead), PrintedNumber: clonePtr(s.PrintedNumber),
		Entity: clonePtr(s.Entity), Level: clonePtr(s.Level), CounterRegister: clonePtr(s.CounterRegister), TitleSpans: clonePtr(s.TitleSpans),
		WidthSP: clonePtr(s.WidthSP), HeightSP: clonePtr(s.HeightSP), Placement: clonePtr(s.Placement),
		Numbered: clonePtr(s.Numbered), Runin: clonePtr(s.Runin), Starred: clonePtr(s.Starred),
		NoteKind: s.NoteKind, HeadingParts: s.HeadingParts.clone(), CaptionParts: s.CaptionParts.clone(),
		Panels: clonePanelRefs(s.Panels), Extra: cloneRecord(s.Extra)}
}

func (s *Style) clone() *Style {
	if s == nil {
		return nil
	}
	return &Style{Source: clonePtr(s.Source), FontName: clonePtr(s.FontName), Encoding: clonePtr(s.Encoding), Family: clonePtr(s.Family),
		Series: clonePtr(s.Series), Shape: clonePtr(s.Shape), Generic: clonePtr(s.Generic), FontID: clonePtr(s.FontID), SizeSP: clonePtr(s.SizeSP),
		Extra: cloneRecord(s.Extra)}
}

// Clone the reading's grid before assigning its document cell IDs and block ownership.
func (grid *Grid) clone() *Grid {
	if grid == nil {
		return nil
	}
	result := &Grid{SchemaVersion: clonePtr(grid.SchemaVersion), RowCount: clonePtr(grid.RowCount), ColumnCount: clonePtr(grid.ColumnCount),
		HeaderRows: slices.Clone(grid.HeaderRows), Cells: slices.Clone(grid.Cells), Extra: cloneRecord(grid.Extra)}
	for i, cell := range result.Cells {
		result.Cells[i] = cell.clone()
	}
	return result
}

func (cell *Cell) clone() *Cell {
	result := &Cell{ID: clonePtr(cell.ID), Row: clonePtr(cell.Row), Column: clonePtr(cell.Column), Rowspan: clonePtr(cell.Rowspan), Colspan: clonePtr(cell.Colspan),
		Role: clonePtr(cell.Role), Alignment: clonePtr(cell.Alignment), Children: slices.Clone(cell.Children), Content: slices.Clone(cell.Content), Extra: cloneRecord(cell.Extra)}
	for i, span := range result.Content {
		result.Content[i] = span.clone()
	}
	return result
}

func (span *Span) clone() *Span {
	if span == nil {
		return nil
	}
	return &Span{Type: span.Type, Text: clonePtr(span.Text), Node: clonePtr(span.Node), LinkLabel: clonePtr(span.LinkLabel), LinkTarget: clonePtr(span.LinkTarget),
		Label: clonePtr(span.Label), Target: clonePtr(span.Target), Callsite: clonePtr(span.Callsite), ID: clonePtr(span.ID),
		Grid: span.Grid.clone(), Name: clonePtr(span.Name), Image: span.Image.clone(), Asset: clonePtr(span.Asset),
		WidthSP: clonePtr(span.WidthSP), HeightSP: clonePtr(span.HeightSP), DepthSP: clonePtr(span.DepthSP),
		MarginLeftSP: clonePtr(span.MarginLeftSP), MarginRightSP: clonePtr(span.MarginRightSP), SourceLine: clonePtr(span.SourceLine),
		Placement: cloneRecord(span.Placement), Source: clonePtr(span.Source), SourceFile: clonePtr(span.SourceFile),
		Alt: clonePtr(span.Alt), AltProvenance: clonePtr(span.AltProvenance), LongDescription: clonePtr(span.LongDescription),
		DescriptionDetails: clonePtr(span.DescriptionDetails), Decorative: clonePtr(span.Decorative), Style: span.Style.clone(),
		Color: clonePtr(span.Color), Lang: clonePtr(span.Lang), GlyphName: clonePtr(span.GlyphName), Decoration: clonePtr(span.Decoration),
		Script: clonePtr(span.Script), LineBreak: span.LineBreak, Citation: clonePtr(span.Citation), CitationLink: clonePtr(span.CitationLink),
		BibliographyEntry: clonePtr(span.BibliographyEntry), ExternalLink: clonePtr(span.ExternalLink), Extra: cloneRecord(span.Extra)}
}
