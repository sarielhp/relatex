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
	report := BuildSemanticReport(printedEnabled, contexts, facts)
	dropUntitledRuninHeadings(report, records)
	return report, nil
}

// dropUntitledRuninHeadings removes the heading semantics of a run-in heading whose title
// printed nothing (an empty \paragraph{}: TeX sets only its after-skip, and the text that
// follows is ordinary paragraph text), so its paragraph carries no heading semantics and no
// title (papers6/0793, case 20261211-empty-paragraph-parbox-heading). A run-in heading keeps
// its semantics when a flow candidate of its own entity sets runin_title items, or when a
// formula stamped with its entity sits in a run-in title set under another context. Only a
// heading whose own candidate shipped with items is dropped: a heading with no candidate of
// its entity, or no items to read, keeps today's semantics.
func dropUntitledRuninHeadings(report SemanticReportResult, records []map[string]any) {
	shipped, titled := runinTitleEntities(records, formulaHeadings(records))
	for key, entry := range report {
		if entry.Kind != "heading" || entry.Fields.Runin == nil || !*entry.Fields.Runin {
			continue
		}
		if shipped[entry.Entity] && !titled[entry.Entity] {
			delete(report, key)
		}
	}
}

// formulaHeadings maps each formula a math record stamps with an entity to that entity.
func formulaHeadings(records []map[string]any) map[int64]int64 {
	headings := map[int64]int64{}
	for _, record := range records {
		if record["kind"] != "math" {
			continue
		}
		entity, isEntity := record["entity"].(int64)
		formula, isFormula := record["formula"].(int64)
		if isEntity && isFormula {
			headings[formula] = entity
		}
	}
	return headings
}

// runinTitleEntities are the entities whose flow candidate shipped items, and those that set a
// run-in title: through a runin_title item of their own candidate or a formula stamped with them.
func runinTitleEntities(records []map[string]any, formulaHeading map[int64]int64) (map[int64]bool, map[int64]bool) {
	shipped, titled := map[int64]bool{}, map[int64]bool{}
	for _, record := range records {
		if record["kind"] != "flow_candidate" {
			continue
		}
		entity, ok := record["entity"].(int64)
		items, hasItems := record["items"].([]any)
		if !ok || !hasItems {
			continue
		}
		shipped[entity] = true
		markRuninTitles(items, entity, formulaHeading, titled)
	}
	return shipped, titled
}

// markRuninTitles marks entity, and the heading of any formula set in a runin_title item, as titled.
func markRuninTitles(items []any, entity int64, formulaHeading map[int64]int64, titled map[int64]bool) {
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok || item["runin_title"] != true {
			continue
		}
		titled[entity] = true
		if formula, ok := item["formula"].(int64); ok {
			if heading, found := formulaHeading[formula]; found {
				titled[heading] = true
			}
		}
	}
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
		fields.Starred = semanticValue[bool](row, "starred", wire)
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
		setSemanticValue(row, other, "starred", fields.Starred)
	}
}

func setSemanticValue[T any](row, other map[string]any, key string, field *T) {
	if field != nil {
		row[key] = *field
	} else if value, present := other[key]; present {
		row[key] = value
	}
}
