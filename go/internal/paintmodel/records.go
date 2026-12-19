package paintmodel

import (
	"fmt"
	"strconv"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func refusal(format string, args ...any) stagefail.Failure {
	return stagefail.Failure{Message: fmt.Sprintf(format, args...)}
}

// recordReader keeps the first shape or lookup refusal while decoding one record.
type recordReader struct{ err error }

func (r *recordReader) field(record map[string]any, key string) any {
	if r.err != nil {
		return nil
	}
	value, ok := record[key]
	if !ok {
		r.err = missingKey(key)
	}
	return value
}

func readValue[T any](r *recordReader, value any, label string) T {
	result, ok := value.(T)
	if !ok && r.err == nil {
		r.err = refusal("expected %s, got %T", label, value)
	}
	return result
}

func recordValue(r *recordReader, value any) map[string]any {
	return readValue[map[string]any](r, value, "an object")
}

func readRecord(r *recordReader, record map[string]any, key string) map[string]any {
	return recordValue(r, r.field(record, key))
}

func readList(r *recordReader, record map[string]any, key string) []any {
	return readValue[[]any](r, r.field(record, key), "an array")
}

func readText(r *recordReader, record map[string]any, key string) string {
	return readValue[string](r, r.field(record, key), "a string")
}

func readInt(r *recordReader, record map[string]any, key string) int64 {
	return readValue[int64](r, r.field(record, key), "an integer")
}

// stringValue reads the recorded string form of a slot or identifier.
func stringValue(r *recordReader, value any) string {
	switch typed := value.(type) {
	case int64:
		return strconv.FormatInt(typed, 10)
	case nil:
		return ""
	default:
		return readValue[string](r, value, "a string")
	}
}

func readCoordinates(record map[string]any, key string, count int) ([]float64, error) {
	var read recordReader
	values := readList(&read, record, key)
	if read.err != nil {
		return nil, read.err
	}
	return geometry.ReadNumbers(values, count)
}

func readOptionalNumber(read *recordReader, record map[string]any, key string) float64 {
	if value, present := record[key]; present {
		number, ok := canonjson.AsNumber(value)
		if !ok && read.err == nil {
			read.err = refusal("expected a number, got %T", value)
		}
		return number
	}
	return 0
}

func nativeFontInput(record map[string]any, rawFont any) NativeGlyphInput {
	font, named := rawFont.(string)
	slot, hasSlot := record["slot"]
	number, valid := slot.(int64)
	return NativeGlyphInput{Font: font, InvalidFont: !named, HasSlot: hasSlot, Slot: number, InvalidSlot: hasSlot && !valid}
}

func missingKey(key string) stagefail.Failure {
	return stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true}
}
