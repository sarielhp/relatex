package sourcemap

import (
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// Fragment is the native geometry retained by a logical word.
type Fragment struct {
	ID   string
	Page int64
	Text string
	// Geometry retains the JSON number types from the native word.
	Boxes    [][4]any
	Baseline [2]any
}

// Group is a source-confirmed logical word and its native fragments.
type Group struct {
	ID, Text, NormalizedText, DisplayText, SourcePrecision string
	Fragments                                              []Fragment
	Origins                                                []SourceOrigin
}

// Record builds the logical word for a chain of native fragments.
func Record(chain []Fragment, origins []SourceOrigin) (Group, error) {
	if len(chain) == 0 {
		return Group{}, mapError("runtime error: index out of range [0] with length 0")
	}
	fragments := slices.Clone(chain)
	texts, ids := make([]string, len(chain)), make([]any, len(chain))
	for index, fragment := range chain {
		texts[index], ids[index] = fragment.Text, fragment.ID
		fragments[index].Boxes = slices.Clone(fragment.Boxes)
	}
	precisions := make([]string, len(origins))
	for index, origin := range origins {
		precisions[index] = origin.Precision
	}
	group, err := describeGroup(ids, texts, precisions)
	group.Fragments, group.Origins = fragments, origins
	return group, err
}

func describeGroup(ids []any, texts, precisions []string) (Group, error) {
	digest, err := canonjson.Digest(ids)
	if err != nil {
		return Group{}, refusal("%v", err)
	}
	text := JoinedTextStrings(texts)
	unique := []string{}
	for _, precision := range precisions {
		if !slices.Contains(unique, precision) {
			unique = append(unique, precision)
		}
	}
	return Group{ID: "source-word-" + digest[:24], Text: text, NormalizedText: norm.NFKC.String(text),
		DisplayText: strings.Join(texts, ""), SourcePrecision: strings.Join(unique, ",")}, nil
}

// Map encodes the logical word at the source-map JSON boundary.
func (g Group) Map() map[string]any {
	wire := groupJSON{ids: make([]any, len(g.Fragments)), boxes: []any{},
		fragments: make([]any, len(g.Fragments)), origins: make([]any, len(g.Origins))}
	for index, fragment := range g.Fragments {
		boxes, baseline := encodeBoxes(fragment.Boxes), encodeBaseline(fragment.Baseline)
		if index == 0 {
			wire.page, wire.baseline = fragment.Page, jsonArray(baseline)
		}
		// Canonical comparison has always treated page numbers as floats.
		if float64(fragment.Page) == float64(g.Fragments[0].Page) {
			wire.boxes = append(wire.boxes, copyBoxes(boxes)...)
		}
		wire.ids[index] = fragment.ID
		wire.fragments[index] = fragmentJSON(fragment.ID, fragment.Page, boxes, baseline)
	}
	for index, origin := range g.Origins {
		wire.origins[index] = origin.Map()
	}
	return wire.object(g)
}

type groupJSON struct {
	page                                     any
	ids, baseline, boxes, fragments, origins []any
}

func (w *groupJSON) object(g Group) map[string]any {
	return map[string]any{"schema_version": GroupVersion, "id": g.ID,
		"text": g.Text, "normalized_text": g.NormalizedText, "display_text": g.DisplayText,
		"word_ids": w.ids, "page": w.page, "baseline": w.baseline, "boxes": w.boxes,
		"fragments": w.fragments, "origins": w.origins, "source_precision": g.SourcePrecision,
		"precision": "inferred source-confirmed continuation; native fragments and literal hyphen retained"}
}

func fragmentJSON(id, page any, boxes, baseline []any) map[string]any {
	return map[string]any{"id": id, "page": page, "boxes": boxes, "baseline": baseline}
}

func jsonArray[T any](values []T) []any {
	result := make([]any, len(values))
	for index, value := range values {
		result[index] = value
	}
	return result
}

func encodeBoxes(boxes [][4]any) []any {
	result := make([]any, len(boxes))
	for index, box := range boxes {
		result[index] = jsonArray(box[:])
	}
	return result
}

func encodeBaseline(point [2]any) []any {
	for index, coordinate := range point {
		if coordinate == nil {
			point[index] = 0.0
		}
	}
	return jsonArray(point[:])
}

// SourceOrigin is a source origin with its bound digest and byte offsets.
type SourceOrigin struct {
	Origin
	SourceSHA256 string
	ByteOffsets  []int64
	SpanUnits    *string
}

// Map encodes a source origin at the JSON boundary.
func (o SourceOrigin) Map() map[string]any {
	row := map[string]any{"file": o.File, "line": o.Line, "precision": o.Precision, "source_sha256": o.SourceSHA256}
	if o.EndLine != nil {
		row["end_line"] = *o.EndLine
	}
	if o.Characters != nil {
		row["characters"] = jsonArray(o.Characters)
	}
	if o.ByteOffsets != nil {
		row["byte_offsets"] = jsonArray(o.ByteOffsets)
	}
	if o.SpanUnits != nil {
		row["span_units"] = *o.SpanUnits
	}
	if o.NativeColumn != nil {
		row["native_column"] = *o.NativeColumn
	}
	if o.NativeHint != nil {
		hint := map[string]any{}
		if o.NativeHint.Line != nil {
			hint["line"] = *o.NativeHint.Line
		}
		if o.NativeHint.Column != nil {
			hint["column"] = *o.NativeHint.Column
		}
		row["native_hint"] = hint
	}
	return row
}
