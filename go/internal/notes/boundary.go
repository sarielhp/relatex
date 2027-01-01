package notes

import (
	"errors"
	"maps"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/records"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
	"github.com/sarielhp/relatex/internal/structure"
)

var noteFields = map[string][]string{
	"note_mark": {"seq", "kind", "type", "source", "mark", "number", "label"},
	"note_body": {"seq", "kind", "type", "source", "note", "entity", "parent", "number", "marks"},
}

func fetchVal(m map[string]any, key string) any {
	value, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return value
}

func asStr(value any) string {
	s, ok := value.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", value)
	}
	return s
}

// DecodeStreamData reads the collector records used by the notes area.
func DecodeStreamData(all []map[string]any) (_ StreamData, err error) {
	if len(all) == 0 {
		return StreamData{}, stagefail.Failure{Message: "missing collector header for notes"}
	}
	defer stagefail.Recover(&err)
	protocol, _ := all[0]["protocol"].(string)
	adapter, _ := all[0]["adapter"].(string)
	data := StreamData{
		Protocol:     protocol,
		Adapter:      adapter,
		NotesEnabled: stream.Enabled(all[0], "notes-0.1"),
		ListsEnabled: stream.Enabled(all[0], "lists-0.1"),
	}
	data.Frames, data.Parts, err = readStructuralRecords(all)
	if err != nil {
		return StreamData{}, err
	}
	for _, record := range all {
		decodeStreamRecord(&data, record)
	}
	return data, nil
}

func readStructuralRecords(all []map[string]any) (_ []records.Frame, _ []records.BlockPart, err error) {
	defer recoverStructuralRecord(&err)
	return records.Frames(all), records.BlockParts(all), nil
}

// The structural decoders report a broken collector contract with a string panic.
func recoverStructuralRecord(err *error) {
	switch recovery := recover().(type) {
	case nil:
	case string:
		*err = errors.New(recovery)
	default:
		panic(recovery)
	}
}

func decodeStreamRecord(data *StreamData, record map[string]any) {
	switch fetchVal(record, "kind") {
	case "context":
		entity, validEntity := record["entity"].(int64)
		parent, validParent := record["parent"].(int64)
		box, hasBox := record["box_entity"].(int64)
		seq, _ := record["seq"].(int64)
		role, _ := fetchVal(record, "role").(string)
		data.Contexts = append(data.Contexts, ContextRec{
			Seq: seq, Entity: entity, Parent: parent, BoxEntity: box, Role: role,
			HasBox: hasBox, ValidEntity: validEntity, ValidParent: validParent,
		})
	case "flow_candidate":
		owner, _ := fetchVal(record, "owner").(int64)
		seq, _ := record["seq"].(int64)
		entity, hasEntity := record["entity"].(int64)
		box, hasBox := record["box_entity"].(int64)
		data.Owners = append(data.Owners, OwnerRec{
			Owner: owner, Seq: seq, Entity: entity, BoxEntity: box,
			HasBox: hasBox, HasEntity: hasEntity,
		})
	case "note":
		switch ojson.ToS(record["type"]) {
		case "mark":
			data.Marks = append(data.Marks, decodeMark(record))
		case "body":
			data.Bodies = append(data.Bodies, decodeBody(record))
		}
	case "float", "caption", "equation":
		if record["type"] == "context" {
			entity, hasEntity := fetchVal(record, "entity").(int64)
			number, _ := record["float"].(int64)
			data.FloatDiagnostics = append(data.FloatDiagnostics, structure.DiagnosticRecord{
				Code: asStr(fetchVal(record, "kind")) + "_context", Entity: entity, HasEntity: hasEntity, Float: number,
			})
		}
	case "label":
		entity, _ := fetchVal(record, "entity").(int64)
		data.Labels = append(data.Labels, LabelRec{
			Name:   asStr(fetchVal(record, "name")),
			Entity: entity,
			Number: asStr(fetchVal(record, "number")),
		})
	case "math":
		formula, _ := fetchVal(record, "formula").(int64)
		data.Maths = append(data.Maths, MathRec{
			Formula: formula,
			MathML:  asStr(fetchVal(record, "mathml")),
		})
	}
}

func decodeMark(record map[string]any) MarkRec {
	number, isStr := record["number"].(string)
	src, _ := fetchVal(record, "source").(string)
	valid := hasProvenanceKeys(record, "note_mark") && isStr && validPrinted(record)
	id, isInt := record["mark"].(int64)
	label, labelOK := record["label"].(string)
	if valid && isInt && id > 0 && !labelOK {
		stagefail.Fail("Invalid footnote mark label")
	}
	seq, _ := record["seq"].(int64)
	var printed *evidence.Printed
	if obs, ok := evidence.ObservedPrinted(record); ok {
		printed = &obs
	}
	markID := id
	if !isInt {
		markID = 0
	}
	return MarkRec{Seq: seq, Mark: markID, Source: src, Number: number, Label: label, Printed: printed, Valid: valid}
}

func decodeBody(record map[string]any) BodyRec {
	number, isStr := record["number"].(string)
	src, _ := fetchVal(record, "source").(string)
	valid := hasProvenanceKeys(record, "note_body") && isStr && validPrinted(record)
	id, validNote := record["note"].(int64)
	entity, validEntity := record["entity"].(int64)
	parent, validParent := record["parent"].(int64)
	seq, _ := record["seq"].(int64)
	marks, validMarks := decodeMarks(record["marks"])
	var printed *evidence.Printed
	if obs, ok := evidence.ObservedPrinted(record); ok {
		printed = &obs
	}
	title, _ := record["title"].(bool)
	return BodyRec{
		Seq: seq, Note: id, Entity: entity, Parent: parent, Source: src, Number: number,
		Marks: marks, Title: title, Printed: printed,
		Valid: valid, ValidMarks: validMarks, ValidNote: validNote, ValidEntity: validEntity, ValidParent: validParent,
	}
}

func decodeMarks(raw any) ([]int64, bool) {
	if m, ok := raw.(map[string]any); ok && len(m) == 0 {
		return []int64{}, true
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	marks := make([]int64, len(list))
	for index, value := range list {
		id, isInt := value.(int64)
		if !isInt {
			return nil, false
		}
		marks[index] = id
	}
	return marks, true
}

func hasProvenanceKeys(record map[string]any, code string) bool {
	size := len(record)
	if _, printed := record["printed"]; printed {
		size--
	}
	if code == "note_body" && record["title"] == true {
		size--
	}
	// foot: the number of the minipage at whose foot the body is set.
	if foot, ok := record["foot"].(int64); code == "note_body" && ok && foot > 0 {
		size--
	}
	expected := noteFields[code]
	if size != len(expected) {
		return false
	}
	for _, key := range expected {
		if _, ok := record[key]; !ok {
			return false
		}
	}
	return true
}

func validPrinted(record map[string]any) bool {
	printed, present := record["printed"]
	if !present {
		return true
	}
	_, isObject := printed.(map[string]any)
	return isObject
}

// ApplySpanRecord applies the notes projection to a serialized reading span.
func ApplySpanRecord(raw map[string]any, span *Span) {
	if span.ReplacedWithText {
		keepKeys(raw, "text", "style", "citation", "citation_link", "bibliography_entry")
		raw["type"] = "text"
		return
	}
	if span.LinkedTyped {
		keepKeys(raw, "text", "style")
		raw["type"] = "note_reference"
		raw["id"] = span.ID
		raw["mark"] = span.Mark
		raw["note"] = span.Note
		raw["target_block"] = span.TargetBlock
		return
	}
	if span.Type == "text" {
		if _, hadText := raw["text"]; hadText {
			raw["text"] = span.Text
		}
		return
	}
	if span.Type == "note_reference" && span.ID != "" {
		raw["id"] = span.ID
		if span.HasNote {
			raw["note"] = span.Note
		}
		if span.TargetBlock != "" {
			raw["target_block"] = span.TargetBlock
		}
	}
}

func keepKeys(raw map[string]any, allowed ...string) {
	kept := map[string]any{}
	for _, key := range allowed {
		if value, ok := raw[key]; ok {
			kept[key] = value
		}
	}
	for key := range raw {
		delete(raw, key)
	}
	maps.Copy(raw, kept)
}

// ReportRecord encodes the notes report using the caller's reading block encoder.
func (s *StyleRecords) ReportRecord(rep Report, blockRecord func(*Block) map[string]any) map[string]any {
	notesList := make([]any, len(rep.Notes))
	for index, item := range rep.Notes {
		notesList[index] = s.noteReportToMap(item, blockRecord)
	}
	diags := make([]any, len(rep.Diagnostics))
	for index, d := range rep.Diagnostics {
		diags[index] = DiagnosticRecord(d)
	}
	return map[string]any{
		"status":          rep.Status,
		"notes":           notesList,
		"discarded_notes": int64SliceToAny(rep.DiscardedNotes),
		"discarded_marks": int64SliceToAny(rep.DiscardedMarks),
		"diagnostics":     diags,
	}
}

// DiagnosticRecord encodes one diagnostic from the notes projection.
func DiagnosticRecord(d Diagnostic) map[string]any {
	entry := map[string]any{"code": d.Code}
	if d.HasMark {
		entry["mark"] = d.Mark
	}
	if d.HasNote {
		entry["note"] = d.Note
	}
	return entry
}

func (s *StyleRecords) noteReportToMap(item NoteReport, blockRecord func(*Block) map[string]any) map[string]any {
	rawBlocks := make([]any, len(item.Blocks))
	for index, block := range item.Blocks {
		rawBlocks[index] = copyJSONObject(blockRecord(block))
	}
	labels := make([]any, len(item.Labels))
	for index, lbl := range item.Labels {
		entry := map[string]any{"block": lbl.Block, "text": lbl.Text}
		if lbl.HasStyle {
			entry["style"] = s.record(lbl.Style)
		}
		if lbl.HasOccurrence {
			entry["occurrence"] = lbl.Occurrence
		}
		labels[index] = entry
	}
	calls := make([]any, len(item.Callsites))
	for index, call := range item.Callsites {
		calls[index] = map[string]any{"id": call.ID, "mark": call.Mark, "block": call.Block}
	}
	entry := map[string]any{
		"id": item.ID, "entity": item.Entity, "parent": item.Parent,
		"blocks": rawBlocks, "labels": labels, "callsites": calls,
		"structure": structure.ResultToMap(item.Structure),
	}
	if item.HasNumber {
		entry["number"] = item.Number
	}
	return entry
}

func int64SliceToAny(values []int64) []any {
	out := make([]any, len(values))
	for index, v := range values {
		out[index] = v
	}
	return out
}
