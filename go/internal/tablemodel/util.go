package tablemodel

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// RichSource is the source of the collector's native rich table records (RichTableEvidence::SOURCE).
const RichSource = "native-array-cells"

// LineIndentKey is the table origin field of a row break's span (the reading puts the break
// before a box's row in a cell, the grid reads it): the next row's leading width in sp.
const LineIndentKey = "line_indent_sp"

// ParagraphStartKey is the table origin field of the first span of a paragraph that starts inside a cell's text (the
// collector's paragraph boundary slot fact, read at the flow item): the cell's paragraph breaks.
const ParagraphStartKey = "paragraph_start"

// CaptionStartKey is the table origin field of that span when the paragraph is a numbered caption TeX set (its caption_context
// entity): the cell's paragraph block is that caption (papers3/0776).
const CaptionStartKey = "caption_start"

// BlocksKey is the grid cell field that holds a cell's blocks until the document names them (paperdoc turns each into a
// node and the cell's `children` lists their ids).
const BlocksKey = "blocks"

// Block kinds of a cell: the paragraph, the nested table (one grid span), the list and its items.
const (
	BlockParagraph = "paragraph"
	BlockTable     = "table"
	BlockList      = "list"
	BlockItem      = "item"
)

var (
	contractsMutex sync.Mutex
	contracts      = map[string]map[string]any{}
)

// loadContract reads a schema from schemas/, cached once per root path.
func loadContract(root, name string) map[string]any {
	contractsMutex.Lock()
	defer contractsMutex.Unlock()
	path := filepath.Join(root, "schemas", name)
	if loaded, ok := contracts[path]; ok {
		return loaded
	}
	file, err := os.Open(path)
	if err != nil {
		panic(schema.ContractError{Err: fmt.Errorf("tables: read contract: %w", err)})
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		panic(schema.ContractError{Err: fmt.Errorf("tables: parse contract: %w", err)})
	}
	mapped, ok := value.(map[string]any)
	if !ok {
		panic(schema.ContractError{Err: fmt.Errorf("tables: contract %s is not a JSON object", name)})
	}
	contracts[path] = mapped
	return mapped
}

func fetchKey(m map[string]any, key string) any {
	val, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return val
}

func asMap(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return m
}

func asList(v any) []any {
	list, ok := v.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", v)
	}
	return list
}

func listOf(v any) []any {
	if v == nil {
		return []any{}
	}
	if m, ok := v.(map[string]any); ok && len(m) == 0 {
		return []any{}
	}
	return asList(v)
}

func fetchOr(m map[string]any, key string, fallback any) any {
	if val, ok := m[key]; ok {
		return val
	}
	return fallback
}

// rubyInspect is String#inspect for the identifiers in lookup messages.
func rubyInspect(text string) string {
	encoded, err := canonjson.Marshal(text)
	if err != nil {
		return text
	}
	return string(encoded)
}

// key is a Ruby Hash key for JSON values: values that are eql? share it (1 and 1.0 do not).
func key(values ...any) string {
	encoded, err := canonjson.Marshal(values)
	if err != nil {
		failModel("%v", err)
	}
	return string(encoded)
}

// Inspect is Ruby's #inspect for the scalar keys of a KeyError message.
func Inspect(value any) string {
	switch typed := value.(type) {
	case string:
		return strconv.Quote(typed)
	case nil:
		return "nil"
	}
	encoded, err := canonjson.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(encoded)
}

// asNumber extracts a numeric JSON value as float64.
func asNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case int64:
		return float64(typed), true
	case canonjson.Float:
		return float64(typed), true
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	}
	return 0, false
}

// positiveInt reports whether value is a positive JSON integer.
func positiveInt(value any) bool {
	if integer, ok := value.(int64); ok {
		return integer > 0
	}
	if big, ok := value.(canonjson.Integer); ok {
		return len(big) > 0 && big[0] != '-' && big != "0"
	}
	return false
}

// number is a numeric value as a float64; anything else is a type failure.
func number(value any) float64 {
	result, ok := asNumber(value)
	if !ok {
		failModel("%s can't be coerced into Integer", Inspect(value))
	}
	return result
}

func sub(left, right any) any {
	a, aInt := left.(int64)
	b, bInt := right.(int64)
	if aInt && bInt {
		return a - b
	}
	return number(left) - number(right)
}

func positive(value any) bool { return number(value) > 0 }

func isZero(value any) bool { return number(value) == 0 }

// half is value / 2: floor division for an Integer, as Ruby divides.
func half(value any) any {
	if integer, ok := value.(int64); ok {
		return floorDiv(integer, 2)
	}
	return number(value) / 2
}

func floorDiv(value, divisor int64) int64 {
	quotient := value / divisor
	if (value%divisor != 0) && ((value < 0) != (divisor < 0)) {
		quotient--
	}
	return quotient
}

// Sum is Array#sum: exact while the values are Integers, then Kahan-Babuska compensated
// summation once a Float appears, as Ruby sums.
func Sum(values []any) any {
	var integer int64
	index := 0
	for ; index < len(values); index++ {
		value, ok := values[index].(int64)
		if !ok {
			break
		}
		integer += value
	}
	if index == len(values) {
		return integer
	}
	total, compensation := float64(integer), 0.0
	for _, value := range values[index:] {
		x := number(value)
		if math.IsNaN(total) {
			continue
		}
		if math.IsNaN(x) || math.IsInf(x, 0) {
			total = x
			continue
		}
		next := total + x
		if math.Abs(total) >= math.Abs(x) {
			compensation += (total - next) + x
		} else {
			compensation += (x - next) + total
		}
		total = next
	}
	return total + compensation
}

func compareNumbers(a, b any) int {
	x, y := number(a), number(b)
	switch {
	case x < y:
		return -1
	case x > y:
		return 1
	}
	return 0
}

// valuesEqual is Ruby's == on JSON values: numbers compare by value (1 == 1.0), slices and maps element-by-element.
func valuesEqual(left, right any) bool {
	return canonjson.Equal(left, right)
}

// SortValues is Array#sort on JSON values (numbers, strings or lists of them).
func SortValues(list []any) []any {
	result := slices.Clone(list)
	slices.SortStableFunc(result, CompareValues)
	return result
}

// containsEql is include? with eql? (Array#uniq's equality): 1 and 1.0 differ.
func containsEql(list []any, value any) bool {
	target := key(value)
	for _, item := range list {
		if key(item) == target {
			return true
		}
	}
	return false
}

// uniqueValues is Array#uniq (eql?).
func uniqueValues(list []any) []any {
	result := make([]any, 0, len(list))
	seen := make(map[string]bool, len(list))
	for _, value := range list {
		if name := key(value); !seen[name] {
			seen[name] = true
			result = append(result, value)
		}
	}
	return result
}

// CompareValues is Ruby's <=>; values it cannot order panic as ArgumentError.
func CompareValues(a, b any) int {
	if x, ok := asNumber(a); ok {
		if y, isNum := asNumber(b); isNum {
			return compareNumbers(x, y)
		}
	}
	if x, ok := a.(string); ok {
		if y, isString := b.(string); isString {
			return strings.Compare(x, y)
		}
	}
	if x, ok := a.([]any); ok {
		if y, isList := b.([]any); isList {
			return compareLists(x, y)
		}
	}
	if a == nil && b == nil {
		return 0
	}
	panic(fmt.Sprintf("tables: comparison of %s with %s failed", Inspect(a), Inspect(b)))
}

func compareLists(left, right []any) int {
	for index := range min(len(left), len(right)) {
		if order := CompareValues(left[index], right[index]); order != 0 {
			return order
		}
	}
	return len(left) - len(right)
}

func negate(value any) any {
	if integer, ok := value.(int64); ok {
		return -integer
	}
	return -number(value)
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

func truthy(value any) bool { return value != nil && value != false }

// rubySpace is the whitespace Ruby's String#strip removes (NUL included, on both sides).
const rubySpace = " \t\n\v\f\r\x00"

func stripSpace(text string) string  { return strings.Trim(text, rubySpace) }
func lstripSpace(text string) string { return strings.TrimLeft(text, rubySpace) }
func rstripSpace(text string) string { return strings.TrimRight(text, rubySpace) }

// segmentDigestMap builds the canonical map representation of a RuleSegment without its id.
func segmentDigestMap(seg RuleSegment) map[string]any {
	result := map[string]any{
		"axis":         seg.Axis,
		"side":         seg.Side,
		"start":        seg.Start,
		"end":          seg.End,
		"thickness_sp": seg.ThicknessSP,
		"offset_sp":    seg.OffsetSP,
	}
	if seg.Look.Style != "" {
		result["style"] = seg.Look.Style
	}
	if seg.Look.HasDashSP {
		result["dash_sp"] = seg.Look.DashSP
	}
	if seg.Look.HasGapSP {
		result["gap_sp"] = seg.Look.GapSP
	}
	if seg.Look.HasLineSP {
		result["line_sp"] = seg.Look.LineSP
	}
	if seg.Look.Color != "" {
		result["color"] = seg.Look.Color
	}
	return result
}
