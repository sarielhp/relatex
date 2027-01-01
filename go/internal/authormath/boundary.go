package authormath

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

func stripText(s string) string { return strings.Trim(s, " \t\n\v\f\r\x00") }

func inspectString(s string) string { return ojson.InspectString(s) }

// Map is the macro as the document stores it.
func (m Macro) Map() map[string]any {
	result := map[string]any{"parameters": m.Parameters, "body": m.Body}
	if m.TextMode {
		result["text_mode"] = true
	}
	if m.Paired.Open != "" {
		result["paired"] = m.Paired.Map()
	}
	return result
}

// Map is the declaration as document.json keeps it (math_macros' paired).
func (p Paired) Map() map[string]any {
	return map[string]any{"before": p.Before, "open": p.Open, "close": p.Close, "after": p.After, "inner": p.Inner}
}

// EncodeMacros encodes the retained author macros for the document.
func EncodeMacros(kept map[string]Macro) map[string]any {
	result := make(map[string]any, len(kept))
	for name, macro := range kept {
		result[name] = macro.Map()
	}
	return result
}

func decodeInspection(inspection map[string]any) Inspection {
	insp := Inspection{
		Order:  map[Reference]int{},
		Groups: map[Reference]GroupRecord{},
	}
	for _, value := range keyList(inspection, "math") {
		insp.Math = append(insp.Math, decodeFormula(expectObj(value)))
	}
	for index, value := range occurrenceRows(inspection) {
		row := expectObj(value)
		rawID := keyVal(row, "id")
		formula := keyVal(row, "formula")
		id := readReference(rawID)
		insp.Occurrences = append(insp.Occurrences, Occurrence{
			ID:         id,
			FormulaKey: readReference(formula),
		})
		id.checkKey(false)
		insp.Order[id] = index
	}
	diagnostics, _ := inspection["diagnostics"].([]any)
	for _, value := range diagnostics {
		row := expectObj(value)
		switch row["code"] {
		case "math_source_group":
			record := decodeGroup(row)
			record.Group.checkKey(false)
			insp.Groups[record.Group] = record
		case "math_macro":
			insp.MacroRecords = append(insp.MacroRecords, decodeMacroRecord(row))
		}
	}
	return insp
}

// occurrenceRows are the collector's retained occurrences and then, as paperdoc reads them, the synthetic ones
// of the inner formulas of dismantled mixed tag rows (reading.tag_formula_occurrences).
func occurrenceRows(inspection map[string]any) []any {
	rows := keyList(keyMap(inspection, "math_retention"), "occurrences")
	reading, _ := inspection["reading"].(map[string]any)
	extra, _ := reading["tag_formula_occurrences"].([]any)
	return slices.Concat(rows, extra)
}

func decodeFormula(entry map[string]any) FormulaRecord {
	var loc *SourceLocation
	if src, ok := entry["source"].(map[string]any); ok {
		loc = decodeSourceLocation(src)
	}
	formula := expectInt(keyVal(entry, "formula"))
	return FormulaRecord{
		FormulaKey: NumberReference(formula),
		Formula:    formula,
		Entity:     readReference(keyVal(entry, "entity")),
		Source:     loc,
	}
}

func decodeGroup(row map[string]any) GroupRecord {
	group := readReference(keyVal(row, "group"))
	file, _ := row["file"].(string)
	line, _ := row["line"].(int64)
	endLine, _ := row["end_line"].(int64)
	env, hasEnv := row["environment"].(string)
	lineNumber, hasLineNumber := canonjson.AsNumber(row["line"])
	return GroupRecord{
		Group:       group,
		File:        file,
		HasFile:     row["file"] != nil,
		Line:        line,
		EndLine:     endLine,
		Environment: env,
		HasEnv:      hasEnv,
		line:        observedLine{present: row["line"] != nil, numeric: hasLineNumber, number: lineNumber},
	}
}

func decodeMacroRecord(row map[string]any) MacroRecord {
	record := MacroRecord{Name: keyStr(row, "name")}
	if meaning := row["meaning"]; meaning != nil {
		record.Meaning, record.HasMeaning = meaning.(string)
		if !record.HasMeaning {
			record.InvalidMeaningType = fmt.Sprintf("%T", meaning)
		}
	}
	return record
}

// Box unhashable input so Reference remains comparable. The lookup still refuses the key.
type unhashableReference struct {
	typeName string
	value    any
}

func readReference(value any) Reference {
	if value != nil && !reflect.ValueOf(value).Comparable() {
		value = &unhashableReference{typeName: fmt.Sprintf("%T", value), value: fontmodel.CloneValue(value)}
	}
	return Reference{value: value}
}

// MarshalJSON writes the observed identifier as a JSON value.
func (r Reference) MarshalJSON() ([]byte, error) {
	value := r.value
	if invalid, ok := value.(*unhashableReference); ok {
		value = invalid.value
	}
	if data, err := canonjson.Marshal(value); err == nil {
		return data, nil
	}
	return json.Marshal(value)
}

// UnmarshalJSON reads an identifier, retaining the collector's numeric types.
func (r *Reference) UnmarshalJSON(data []byte) error {
	value, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	*r = readReference(value)
	return nil
}

func (r Reference) mapValue() any {
	if invalid, ok := r.value.(*unhashableReference); ok {
		return fontmodel.CloneValue(invalid.value)
	}
	return r.value
}

func decodeSourceLocation(src map[string]any) *SourceLocation {
	env, _ := src["environment"].(string)
	loc := &SourceLocation{
		File:        keyStr(src, "file"),
		Line:        expectInt(keyVal(src, "line")),
		EndLine:     expectInt(keyVal(src, "end_line")),
		Environment: env,
		Group:       readReference(src["group"]),
	}
	return loc
}

// Map encodes the author TeX annotation for the document.
func (info *TeXInfo) Map() map[string]any {
	if info == nil {
		return nil
	}
	if info.Status == "unavailable" {
		return map[string]any{"status": "unavailable", "reason": info.Reason}
	}
	m := map[string]any{"status": info.Status, "text": info.Text, "form": info.Form}
	if info.Reason != "" {
		m["reason"] = info.Reason
	}
	if info.Difference != "" {
		m["difference"] = info.Difference
	}
	if info.Environment != "" {
		m["environment"] = info.Environment
	}
	if info.Row > 0 {
		m["row"] = info.Row
		if group := info.Group.mapValue(); group != nil {
			m["group"] = group
		}
	}
	if info.HasRows {
		m["rows"] = info.Rows
	}
	return m
}

func runFontPass(fonts *texsandbox.FontGenerator, logPath string, deadline time.Time, doctor *texsandbox.Doctor,
	arguments []string, directory, tex string, environment map[string]string) {
	fonts.RunPass(logPath, deadline, func() map[string]any {
		wrapped := doctor.WrapWith(arguments, directory, directory, directory, environment, []string{tex})
		return command.Run(wrapped, directory, logPath, 600*time.Second, environment)
	}, nil)
}

type streamMathRow struct {
	entity     Reference
	hasSource  bool
	sourceFile string
	hasGroup   bool
	mathml     string
}

func readStreamMathRows(path string) []streamMathRow {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = file.Close() }()
	rows := []streamMathRow{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<30)
	for scanner.Scan() {
		value, decodeErr := canonjson.Decode(strings.NewReader(scanner.Text()))
		row, isMap := value.(map[string]any)
		if decodeErr != nil || !isMap || row["kind"] != "math" || !truthy(row["formula"]) {
			continue
		}
		location, hasMap := row["source"].(map[string]any)
		var group any
		var fileName string
		if hasMap {
			group = location["group"]
			fileName = fmt.Sprint(nilToEmpty(location["file"]))
		}
		mathmlVal := keyVal(row, "mathml")
		mathmlStr, _ := mathmlVal.(string)
		rows = append(rows, streamMathRow{
			entity:     readReference(keyVal(row, "entity")),
			hasSource:  truthy(row["source"]),
			sourceFile: fileName,
			hasGroup:   truthy(group),
			mathml:     mathmlStr,
		})
	}
	return rows
}

func readCacheList(key string) ([]string, bool) {
	file, err := os.Open(cachePath(key))
	if err != nil {
		return nil, false
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil || value == nil {
		return nil, false
	}
	raw, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, len(raw))
	for i, item := range raw {
		if truthy(item) {
			out[i] = requireString(item)
		}
	}
	return out, true
}

func writeCacheList(key string, mathml []string) {
	path := cachePath(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fail("%v", err)
	}
	items := make([]any, len(mathml))
	for i, value := range mathml {
		items[i] = value
	}
	bytes, err := canonjson.Marshal(items)
	if err != nil {
		fail("%v", err)
	}
	if err := canonjson.WriteAtomic(path, bytes); err != nil {
		fail("%v", err)
	}
}

func requireString(value any) string {
	s, ok := value.(string)
	if !ok {
		fail("expected a string, got %T", value)
	}
	return s
}

func candidateBaseName(file string) string {
	name := filepath.Base(file)
	return strings.TrimSuffix(name, ".tex")
}

func keyVal(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return v
}

func expectObj(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		fail("expected an object, got %T", v)
	}
	return m
}

func expectInt(v any) int64 {
	n, ok := v.(int64)
	if !ok {
		fail("expected an integer, got %T", v)
	}
	return n
}

func keyMap(m map[string]any, key string) map[string]any { return expectObj(keyVal(m, key)) }
func keyStr(m map[string]any, key string) string         { return requireString(keyVal(m, key)) }

func keyList(m map[string]any, key string) []any {
	v := keyVal(m, key)
	l, ok := v.([]any)
	if !ok {
		fail("expected an array, got %T", v)
	}
	return l
}
