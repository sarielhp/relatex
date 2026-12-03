package accessibility

import (
	"fmt"
	"maps"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// AxeResult holds the browser's per-theme evidence. A theme with an empty list was measured.
// Extra retains unrecognized or differently typed JSON fields accepted by the browser boundary.
type AxeResult struct {
	Version     *string
	Tags        []string
	Pages       *int64
	Themes      map[string][]AxeViolation
	OtherThemes JSONFields
	Extra       JSONFields
}

// AxeViolation describes one rule in one theme, including evidence from split books.
type AxeViolation struct {
	// NilRecord preserves a typed nil object in an in-memory list of violations.
	NilRecord        bool
	ID, Impact, Help *string
	Count            *int64
	wireCount        any // original numeric scalar before the browser count conversion
	Tags, Files      []string
	Nodes            []AxeNode
	Extra            JSONFields
}

// AxeNode is a violating element. Axe selectors in Target may include nested arrays.
type AxeNode struct {
	Target        []any
	Failure, File *string
	Extra         JSONFields
}

func objectFailure(value any) error {
	return stagefail.Failure{Message: fmt.Sprintf("expected an object, got %T", value)}
}

// AxeFromRecord reads only array-valued themes as measurements. Within those arrays each entry must be an object.
func AxeFromRecord(raw map[string]any) (_ *AxeResult, err error) {
	defer stagefail.Recover(&err)
	if raw == nil {
		return nil, nil
	}
	fields := maps.Clone(JSONFields(raw))
	result := &AxeResult{
		Version: takeValue[string](fields, "axe"),
		Pages:   takeValue[int64](fields, "pages"),
		Tags:    takeStrings(fields, "tags"),
	}
	themes, ok := fields["themes"].(map[string]any)
	if !ok || themes == nil {
		result.Extra = fields.clone()
		return result, nil
	}
	delete(fields, "themes")
	result.Themes = make(map[string][]AxeViolation, len(themes))
	result.OtherThemes = themes
	result, err = result.resolveThemes()
	if err != nil {
		return nil, err
	}
	result.Extra = fields.clone()
	return result, nil
}

// resolveThemes promotes array-valued fallback evidence without modifying the caller's maps.
func (a *AxeResult) resolveThemes() (_ *AxeResult, err error) {
	if a == nil || a.OtherThemes == nil {
		return a, nil
	}
	defer stagefail.Recover(&err)
	result := *a
	result.Themes = maps.Clone(a.Themes)
	result.OtherThemes = make(JSONFields, len(a.OtherThemes))
	for name, value := range a.OtherThemes {
		if _, explicit := a.Themes[name]; explicit {
			continue
		}
		list, isList := value.([]any)
		if !isList {
			// An extension struct can itself marshal to an array.
			value = snapshot(value)
			list, isList = value.([]any)
		}
		if !isList {
			result.OtherThemes[name] = value
			continue
		}
		parsed, err := axeViolations(list)
		if err != nil {
			return nil, err
		}
		if result.Themes == nil {
			result.Themes = make(map[string][]AxeViolation)
		}
		result.Themes[name] = parsed
	}
	return &result, nil
}

func axeViolations(list []any) ([]AxeViolation, error) {
	if list == nil {
		return nil, nil
	}
	out := make([]AxeViolation, len(list))
	for i, entry := range list {
		entry = snapshot(entry)
		raw, ok := entry.(map[string]any)
		if !ok {
			return nil, objectFailure(entry)
		}
		fields := maps.Clone(JSONFields(raw))
		v := AxeViolation{
			NilRecord: raw == nil,
			ID:        takeValue[string](fields, "id"),
			Impact:    takeValue[string](fields, "impact"),
			Help:      takeValue[string](fields, "help"),
			Tags:      takeStrings(fields, "tags"),
			Files:     takeStrings(fields, "files"),
			Nodes:     takeList(fields, "nodes", axeNode),
		}
		v.Count, v.wireCount = takeCount(fields)
		v.Extra = fields
		out[i] = v
	}
	return out, nil
}

func axeNode(value any) (AxeNode, bool) {
	raw, ok := value.(map[string]any)
	if !ok || raw == nil {
		return AxeNode{}, false
	}
	fields := maps.Clone(JSONFields(raw))
	node := AxeNode{Failure: takeValue[string](fields, "failure"), File: takeValue[string](fields, "file")}
	if target, ok := fields["target"].([]any); ok && target != nil {
		node.Target = snapshot(target)
		delete(fields, "target")
	}
	node.Extra = fields.clone()
	return node, true
}

// The browser reader totals counts through AsNumber, which can round a large integer.
// Keep the wire value for serialization while the typed count is unchanged.
func takeCount(fields JSONFields) (*int64, any) {
	wire := fields["count"]
	n, ok := canonjson.AsNumber(wire)
	if !ok {
		return nil, nil
	}
	delete(fields, "count")
	return new(int64(n)), wire
}

func (v AxeViolation) count() int64 {
	if v.Count != nil {
		return *v.Count
	}
	switch count := snapshot(v.Extra["count"]).(type) {
	case int64:
		return count
	case int:
		return int64(count)
	default:
		n, _ := canonjson.AsNumber(count)
		return int64(n)
	}
}

func (v AxeViolation) putCount(fields JSONFields) {
	if v.Count == nil {
		return
	}
	if original, ok := canonjson.AsNumber(v.wireCount); ok && int64(original) == *v.Count {
		fields["count"] = v.wireCount
		return
	}
	fields["count"] = *v.Count
}

// Record reconstructs the browser evidence from the exported fields, including its original numeric types.
func (a *AxeResult) Record() map[string]any {
	if a == nil {
		return nil
	}
	fields := a.Extra.record()
	putValue(fields, "axe", a.Version)
	putValue(fields, "pages", a.Pages)
	putList(fields, "tags", a.Tags, asValue[string])
	if a.Themes != nil || a.OtherThemes != nil {
		themes := a.OtherThemes.record()
		for name, vs := range a.Themes {
			themes[name] = recordsOf(vs, AxeViolation.record)
		}
		fields["themes"] = themes
	}
	return fields
}

func (v AxeViolation) record() map[string]any {
	if v.NilRecord {
		return nil
	}
	fields := v.Extra.record()
	putValue(fields, "id", v.ID)
	putValue(fields, "impact", v.Impact)
	putValue(fields, "help", v.Help)
	v.putCount(fields)
	putList(fields, "tags", v.Tags, asValue[string])
	putList(fields, "files", v.Files, asValue[string])
	putList(fields, "nodes", v.Nodes, AxeNode.record)
	return fields
}

func (n AxeNode) record() map[string]any {
	fields := n.Extra.record()
	putValue(fields, "failure", n.Failure)
	putValue(fields, "file", n.File)
	if n.Target != nil {
		fields["target"] = snapshot(n.Target)
	}
	return fields
}

func takeValue[T any](fields JSONFields, key string) *T {
	value, ok := fields[key].(T)
	if !ok {
		return nil
	}
	delete(fields, key)
	return &value
}

func takeList[T any](fields JSONFields, key string, read func(any) (T, bool)) []T {
	values, ok := fields[key].([]any)
	if !ok || values == nil {
		return nil
	}
	items := make([]T, len(values))
	for i, v := range values {
		item, valid := read(v)
		if !valid {
			return nil
		}
		items[i] = item
	}
	delete(fields, key)
	return items
}

func takeStrings(fields JSONFields, key string) []string {
	return takeList(fields, key, func(v any) (string, bool) { s, ok := v.(string); return s, ok })
}

func putValue[T any](fields JSONFields, key string, value *T) {
	if value != nil {
		fields[key] = *value
	}
}

func putList[T, U any](fields JSONFields, key string, values []T, record func(T) U) {
	if values != nil {
		fields[key] = recordsOf(values, record)
	}
}

func recordsOf[T, U any](items []T, record func(T) U) []any {
	if items == nil {
		return nil
	}
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = record(item)
	}
	return out
}

func asValue[T any](v T) any { return v }

func stringsRecord(list []string) []any {
	if list == nil {
		return []any{}
	}
	return recordsOf(list, asValue[string])
}
