package reading

import (
	stdmaps "maps"

	"github.com/sarielhp/relatex/internal/area/tables"
	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/structure"
)

func isDrawnRule(sp *Span) bool { return paperdoc.DrawnRule(spanToMap(sp)) }

func spanToMap(sp *Span) map[string]any {
	m := map[string]any{"type": sp.Type}
	if sp.Raw != nil {
		m = stdmaps.Clone(sp.Raw)
	}
	if sp.tableProjection != nil {
		m = tables.SpanRecord(sp.tableProjection)
	}
	if sp.GraphicImage != nil {
		m = sp.GraphicImage.Record()
	}
	if sp.RenderedGraphic != nil {
		graphic := sp.RenderedGraphic
		m = map[string]any{"type": "rendered_graphic", "graphic": graphic.Graphic, "page": graphic.Page,
			"region_sp": sp.RegionSP, "depth_sp": graphic.DepthSP}
	}
	syncSpanFields(sp, m)
	if sp.noteProjection != nil {
		notes.ApplySpanRecord(m, sp.noteProjection)
		// Keep reading's original fields when publishing the retained main flow.
		syncSpanFields(sp, m)
	}
	return m
}

func syncSpanFields(sp *Span, m map[string]any) {
	setNonEmpty(m, "id", sp.ID, "color", sp.Color, "lang", sp.Lang)
	setIf(m, "text", sp.Text, sp.HasText)
	setIf(m, "mtext", sp.MathTextBox, sp.MathTextBox != "")
	setIf(m, "page", "true", sp.Page)
	setIf(m, "line_break", true, sp.LineBreak)
	if sp.Style != nil {
		m["style"] = sp.Style.record()
	}
	setIf(m, "glyph_name", sp.GlyphName, sp.HasGlyphName)
	setIf(m, "decoration", sp.Decoration, sp.HasDecoration)
	setIf(m, "script", sp.Script, sp.HasScript)
	setIf(m, "citation", sp.Citation.Citation, sp.Citation.HasCitation)
	setIf(m, "citation_link", sp.Citation.CitationLink, sp.Citation.HasCitationLink)
	setIf(m, "bibliography_entry", sp.Citation.BibliographyEntry, sp.Citation.HasBibEntry)
	setIf(m, "external_link", sp.ExternalLink, sp.HasExternalLink)
	setNonNil(m, "occurrence", sp.Occurrence, "formula", sp.Formula, "reference", sp.Reference,
		"target", sp.Target, "use", sp.Use, "mark", sp.Mark, "note", sp.Note, "symbol", sp.Symbol, "name", sp.Name)
	setIf(m, "display", true, sp.Display)
	if sp.Link != nil {
		lm := map[string]any{"target": sp.Link.Target}
		setIf(lm, "target_block", sp.Link.TargetBlock, sp.Link.HasTargetBlock)
		setIf(lm, "target_row", sp.Link.TargetRow, sp.Link.HasTargetRow)
		setIf(lm, "target_page_total", sp.Link.TargetPageTotal, sp.Link.HasPageTotal)
		m["link"] = lm
	}
	setIf(m, "target_block", sp.TargetBlock, sp.HasTargetBlock)
	setIf(m, "target_row", sp.TargetRow, sp.HasTargetRow)
	setIf(m, "target_page_total", sp.TargetPageTotal, sp.HasPageTotal)
	if sp.Image != nil {
		m["image"] = spanToMap(sp.Image)
	}
	if sp.Type == "rule" {
		m["width_sp"], m["height_sp"], m["depth_sp"] = sp.WidthSP, sp.HeightSP, sp.DepthSP
		if sp.HasMargins {
			m["margin_left_sp"], m["margin_right_sp"] = sp.MarginLeftSP, sp.MarginRightSP
		}
	}
}

func setIf(m map[string]any, key string, value any, ok bool) {
	if ok {
		m[key] = value
	}
}

func setNonNil(m map[string]any, pairs ...any) {
	for i := 0; i+1 < len(pairs); i += 2 {
		if key, ok := pairs[i].(string); ok && pairs[i+1] != nil {
			m[key] = pairs[i+1]
		}
	}
}

func setNonEmpty(m map[string]any, pairs ...string) {
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			m[pairs[i]] = pairs[i+1]
		}
	}
}

func decodeSpanMap(m map[string]any) *Span {
	v := newRecordView(m)
	sp := &Span{
		Type: v.str("type"), ID: v.str("id"), LineBreak: v.get("line_break") == true,
		Color: v.str("color"), Lang: v.str("lang"), Occurrence: v.get("occurrence"), Formula: v.get("formula"),
		Display: v.get("display") == true, Reference: v.get("reference"), Target: v.get("target"),
		Mark: v.get("mark"), Note: v.get("note"), Symbol: v.get("symbol"), Name: v.get("name"),
		WidthSP: v.get("width_sp"), HeightSP: v.get("height_sp"), DepthSP: v.get("depth_sp"), Citation: decodeCitation(v), Raw: m,
	}
	sp.Text, sp.HasText = v.optStr("text")
	if st, ok := v.sub("style"); ok {
		sp.Style = wrapStyle(st.data)
	}
	sp.GlyphName, sp.HasGlyphName = v.optStr("glyph_name")
	sp.Decoration, sp.HasDecoration = v.optStr("decoration")
	sp.Script, sp.HasScript = v.optStr("script")
	sp.ExternalLink, sp.HasExternalLink = v.lookup("external_link")
	sp.TargetBlock, sp.HasTargetBlock = v.lookup("target_block")
	sp.TargetRow, sp.HasTargetRow = v.lookup("target_row")
	sp.TargetPageTotal, sp.HasPageTotal = v.lookup("target_page_total")
	if ml, has := v.lookup("margin_left_sp"); has {
		sp.MarginLeftSP, sp.MarginRightSP, sp.HasMargins = ml, v.get("margin_right_sp"), true
	}
	sp.RegionSP, _ = v.list("region_sp")
	return sp
}

func encodeBlocksSlice(blocks []*Block) []map[string]any {
	out := make([]map[string]any, len(blocks))
	for i, block := range blocks {
		content := make([]any, len(block.Content))
		for j, span := range block.Content {
			content[j] = spanToMap(span)
		}
		out[i] = blockToMap(block, content)
	}
	return out
}

func blockToMap(b *Block, content []any) map[string]any {
	m := map[string]any{"id": b.ID, "type": b.Type, "owner": b.Owner, "entity": b.Entity, "pages": b.Pages, "content": content}
	setIf(m, "title_spans", b.TitleSpans, b.HasTitleSpans)
	setIf(m, "title_entity", b.TitleEntity, b.HasTitleEntity)
	if b.ItemMarker != nil {
		im := map[string]any{"shape": b.ItemMarker.Shape}
		setIf(im, "color", b.ItemMarker.Color, b.ItemMarker.HasColor)
		m["item_marker"] = im
	}
	return m
}

func decodeBlockMap(m map[string]any) *Block {
	v := newRecordView(m)
	b := &Block{ID: v.str("id"), Type: v.str("type"), Owner: v.get("owner"), Entity: v.get("entity")}
	b.Pages, _ = v.list("pages")
	b.TitleSpans, b.HasTitleSpans = v.optInt("title_spans")
	if entity, ok := v.lookup("title_entity"); ok {
		b.TitleEntity, b.HasTitleEntity = entity, true
	}
	if im, ok := v.sub("item_marker"); ok {
		c, hasC := im.lookup("color")
		b.ItemMarker = &ItemMarker{Shape: im.str("shape"), Color: c, HasColor: hasC}
	}
	rawSpans, _ := v.list("content")
	b.Content = make([]*Span, len(rawSpans))
	for i, val := range rawSpans {
		b.Content[i] = decodeSpanMap(expectMap(val))
	}
	return b
}

func encodeDiagnosticsSlice(diags []*Diagnostic) []map[string]any {
	out := make([]map[string]any, len(diags))
	for i, d := range diags {
		out[i] = encodeDiagnostic(d)
	}
	return out
}

func encodeDiagnostic(d *Diagnostic) map[string]any {
	if d.tableDiagnostic != nil {
		return tables.DiagnosticRecord(d.tableDiagnostic)
	}
	if d.noteDiagnostic != nil {
		return notes.DiagnosticRecord(*d.noteDiagnostic)
	}
	if d.Raw != nil {
		return d.Raw
	}
	m := map[string]any{"code": d.Code}
	setNonNil(m, "block", d.Block, "owner", d.Owner, "slot", d.Slot, "formula", d.Formula, "label", d.Label,
		"reference", d.Reference, "target", d.Target, "href", d.Href, "reason", d.Reason, "float", d.Float)
	setIf(m, "table", d.Table, d.HasTable)
	setIf(m, "name", d.Name, d.HasName)
	setIf(m, "nodes", d.Nodes, d.HasNodes)
	setIf(m, "page", d.Page, d.HasPage)
	setIf(m, "line", d.Line, d.HasLine)
	setIf(m, "printed", d.Printed, d.HasPrint)
	setIf(m, "pages", d.Pages, d.Pages != nil)
	if d.HasMarker {
		m["marker"], m["front_mark"] = d.Marker, d.FrontMark
	}
	setIf(m, "formulas", d.Formulas, d.HasForms)
	setIf(m, "lists", d.Lists, d.HasLists)
	setIf(m, "labels", d.Labels, d.HasLabels)
	if d.List != nil {
		m["list"], m["role"], m["items"], m["picture"], m["text"] = d.List, d.Role, d.Items, d.Picture, d.Text
	}
	return m
}

func decodeReadingDiagnostic(raw map[string]any, code string) *Diagnostic {
	feature, _ := raw["feature"].(string)
	return &Diagnostic{Code: code, Label: raw["label"], Target: raw["target"], feature: feature, context: raw["context"], Raw: raw}
}

func encodeTargetsSlice(targets []*Target) []map[string]any {
	out := make([]map[string]any, len(targets))
	for i, t := range targets {
		m := map[string]any{"label": t.Label, "number": t.Number, "anchor": t.Anchor}
		if counter := numberCounter(t.record); counter != "" {
			m["counter"] = counter
		}
		if t.Kind == "document_page_total" {
			m["kind"], m["count"], m["pdf_sha256"] = t.Kind, t.Count, t.PDFSHA256
		} else {
			m["block"] = t.Block
		}
		setIf(m, "row", t.Row, t.HasRow)
		if t.CellID != "" {
			m["grid"], m["cell"] = t.GridID, t.CellID
		}
		if t.Printed != nil && t.Printed.Raw != nil {
			m["printed"] = t.Printed.Raw
		}
		out[i] = m
	}
	return out
}

// ReportRecord is the published reading used by inspection and document assembly.
type ReportRecord struct {
	fields map[string]any
}

// Map returns the serialized fields of the reading.
func (r ReportRecord) Map() map[string]any { return r.fields }

// Blocks reads the published blocks for printed-shadow comparisons.
// A projection can change a published span while the pass retains its original identity.
func (r ReportRecord) Blocks() (_ []*Block, err error) {
	defer stagefail.Recover(&err)
	raw, err := r.blockRecords()
	if err != nil {
		return nil, err
	}
	blocks := make([]*Block, len(raw))
	for i, block := range raw {
		blocks[i] = decodeBlockMap(expectMap(block))
	}
	return blocks, nil
}

func (r ReportRecord) blockRecords() ([]any, error) {
	return requiredField[[]any](r.fields, "blocks", "an array")
}

// occurrenceRecords encodes retention occurrences as id/formula records.
func occurrenceRecords(occurrences []RetentionOccurrence) []any {
	records := make([]any, len(occurrences))
	for i, occurrence := range occurrences {
		records[i] = map[string]any{"id": occurrence.ID, "formula": occurrence.Formula}
	}
	return records
}

// Record encodes the reading for inspection and document assembly.
func (r *Report) Record() ReportRecord {
	blocks, targets, diags := encodeBlocksSlice(r.Blocks), encodeTargetsSlice(r.Targets), encodeDiagnosticsSlice(r.Diagnostics)
	rows := make([]any, len(r.MathRows))
	for i, row := range r.MathRows {
		rows[i] = map[string]any{"id": row.ID, "occurrence": row.Occurrence, "formula": row.Formula,
			"index": row.Index, "mathml_path": row.MathMLPath, "tag": row.Tag}
	}
	structural := structure.UnavailableResult()
	if r.Structure != nil {
		structural = *r.Structure
	}
	result := map[string]any{
		"status": r.Status, "blocks": anyMaps(blocks), "targets": anyMaps(targets),
		"math_rows": rows, "tagged_formulas": r.TaggedFormulas, "merged_tag_formulas": r.MergedTagFormulas,
		"structure":            structure.ResultToMap(structural),
		"discarded_references": r.DiscardedReferences, "discarded_symbols": r.DiscardedSymbols, "diagnostics": anyMaps(diags),
	}
	if r.HasNotes {
		result["notes"] = map[string]any{"status": "unresolved", "notes": []any{}, "discarded_notes": []any{}, "discarded_marks": []any{}, "diagnostics": []any{}}
		if r.Notes != nil {
			result["notes"] = r.Notes.styles.ReportRecord(r.Notes.result, r.Notes.blockRecord)
		}
	}
	setIf(result, "nested_math", r.NestedMath, len(r.NestedMath) > 0)
	setIf(result, "tag_formula_occurrences", occurrenceRecords(r.TagOccurrences), len(r.TagOccurrences) > 0)
	if len(r.MathContinuations) > 0 {
		conts := make([]any, len(r.MathContinuations))
		for i, c := range r.MathContinuations {
			conts[i] = map[string]any{"occurrence": c.Occurrence, "rows": c.Rows}
		}
		result["math_continuations"] = conts
	}
	if len(r.MathReferences) > 0 {
		refs := make([]any, len(r.MathReferences))
		for i, entry := range r.MathReferences {
			spans := make([]any, len(entry.Content))
			for j, sp := range entry.Content {
				spans[j] = spanToMap(sp)
			}
			refs[i] = map[string]any{"occurrence": entry.Occurrence, "content": spans}
		}
		result["math_references"] = refs
	}
	return ReportRecord{fields: result}
}

func anyMaps(list []map[string]any) []any {
	out := make([]any, len(list))
	for i, m := range list {
		out[i] = m
	}
	return out
}
