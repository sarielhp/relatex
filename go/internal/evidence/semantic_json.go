package evidence

import "github.com/sarielhp/relatex/internal/stream"

// semanticJSON carries supplied values outside the native field types through the JSON
// projection, including explicit nulls and collector integers larger than int64.
type semanticJSON struct {
	other map[string]any
}

// SemanticReport reads semantic contexts and printed facts from collector JSON.
func SemanticReport(records []map[string]any) (SemanticReportResult, error) {
	printedEnabled := len(records) > 0 && stream.Enabled(records[0], "printed-0.1")
	contexts := decodeSemanticRecords(records)
	facts, err := decodePrintedFacts(records)
	if err != nil {
		return nil, err
	}
	return BuildSemanticReport(printedEnabled, contexts, facts), nil
}

func decodeSemanticRecords(records []map[string]any) []SemanticRecord {
	var out []SemanticRecord
	for _, record := range records {
		code := semanticCode(record)
		kind, known := semanticKinds[code]
		entity, isInt := record["entity"].(int64)
		if !known || !isInt {
			continue
		}
		out = append(out, SemanticRecord{Code: code, Entity: entity, Fields: decodeSemanticFields(kind, record)})
	}
	return out
}

func semanticCode(record map[string]any) string {
	kind, _ := record["kind"].(string)
	if kind == "diagnostic" {
		code, _ := record["code"].(string)
		return code
	}
	typ, _ := record["type"].(string)
	return kind + "_" + typ
}

func decodeSemanticFields(kind string, row map[string]any) SemanticFields {
	var fields SemanticFields
	wire := &fields.wire
	switch kind {
	case "heading":
		fields.Counter = semanticValue[string](row, "counter", wire)
		fields.Level = semanticValue[int64](row, "level", wire)
		fields.Runin = semanticValue[bool](row, "runin", wire)
	case "theorem":
		fields.Environment = semanticValue[string](row, "environment", wire)
		fields.Title = semanticValue[string](row, "title", wire)
		fields.Counter = semanticValue[string](row, "counter", wire)
		fields.Numbered = semanticValue[bool](row, "numbered", wire)
		fields.CounterRegister = semanticValue[int64](row, "counter_register", wire)
		fields.BeamerBlock = semanticValue[string](row, "beamer_block", wire)
		fields.Untitled = semanticValue[bool](row, "untitled", wire)
	case "equation":
		fields.Environment = semanticValue[string](row, "environment", wire)
	case "float":
		fields.Category = semanticValue[string](row, "category", wire)
	}
	return fields
}

func semanticValue[T any](row map[string]any, key string, wire *semanticJSON) *T {
	value, present := row[key]
	if !present {
		return nil
	}
	if typed, ok := value.(T); ok {
		return &typed
	}
	if wire.other == nil {
		wire.other = map[string]any{}
	}
	wire.other[key] = value
	return nil
}

// Map returns the semantic report in its published JSON shape.
func (r SemanticReportResult) Map() map[string]any {
	if r == nil {
		return nil
	}
	out := make(map[string]any, len(r))
	for key, entry := range r {
		fields := entry.Fields
		row := map[string]any{"kind": entry.Kind, "entity": entry.Entity}
		fields.writeRecord(row, entry.Kind)
		if entry.HasPrintedNumber {
			row["printed_number"] = entry.PrintedNumber
		}
		if entry.HasPrintedHead {
			row["printed_head"] = entry.PrintedHead
		}
		out[key] = row
	}
	return out
}

func (fields SemanticFields) writeRecord(row map[string]any, kind string) {
	other := fields.wire.other
	switch kind {
	case "heading":
		setSemanticValue(row, other, "counter", fields.Counter)
		setSemanticValue(row, other, "level", fields.Level)
		setSemanticValue(row, other, "runin", fields.Runin)
	case "theorem":
		setSemanticValue(row, other, "environment", fields.Environment)
		setSemanticValue(row, other, "title", fields.Title)
		setSemanticValue(row, other, "counter", fields.Counter)
		setSemanticValue(row, other, "numbered", fields.Numbered)
		setSemanticValue(row, other, "counter_register", fields.CounterRegister)
		setSemanticValue(row, other, "beamer_block", fields.BeamerBlock)
		setSemanticValue(row, other, "untitled", fields.Untitled)
	case "equation":
		setSemanticValue(row, other, "environment", fields.Environment)
	case "float":
		setSemanticValue(row, other, "category", fields.Category)
	}
}

func setSemanticValue[T any](row, other map[string]any, key string, field *T) {
	if field != nil {
		row[key] = *field
	} else if value, present := other[key]; present {
		row[key] = value
	}
}
