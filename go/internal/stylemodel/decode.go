package stylemodel

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
)

// DecodeCatalog reads the observed font declarations into typed styles.
func DecodeCatalog(records []map[string]any) (_ map[int64]Style, err error) {
	defer stagefail.Recover(&err)
	return decodeCatalog(records), nil
}

func decodeCatalog(records []map[string]any) map[int64]Style {
	rows := []map[string]any{}
	for _, row := range records {
		if row["kind"] == "font" && row["type"] == "declared" {
			rows = append(rows, row)
		}
	}
	if len(rows) > 0 && !stream.Enabled(records[0], "text-style-0.1") {
		stagefail.Fail("Font declarations without text-style extension")
	}
	decls := make([]FontDecl, 0, len(rows))
	seen := make(map[int64]bool, len(rows))
	for _, row := range rows {
		styleMap := Validate(fetchKey(row, "style"))
		font, isInt := row["font"].(int64)
		fontID, isFontID := styleMap["font_id"].(int64)
		if !hasAllKeys(row, "seq", "kind", "type", "source", "font", "style") || row["source"] != "nfss-selectfont" ||
			!isInt || !isFontID || font != fontID || seen[font] {
			stagefail.Fail("Invalid or duplicate text font declaration")
		}
		decoded, _ := DecodeStyle(styleMap)
		decls = append(decls, FontDecl{Seq: requireAs[int64](fetchKey(row, "seq"), "an integer"), Font: font, Style: decoded})
		seen[font] = true
	}
	styles, err := BuildCatalog(decls, decodeConflicts(records), decodeCandidates(records))
	if err != nil {
		stagefail.Fail("%s", err.Error())
	}
	return styles
}

func decodeConflicts(records []map[string]any) []FontConflict {
	var out []FontConflict
	for _, row := range records {
		if row["kind"] != "font" || row["type"] != "conflict" {
			continue
		}
		font, hasFont := row["font"].(int64)
		seq := int64(0)
		if value, present := row["seq"]; present {
			seq = requireAs[int64](value, "an integer")
		}
		fieldsMap, isMap := row["fields"].(map[string]any)
		fields := make([]string, 0, len(fieldsMap))
		for k := range fieldsMap {
			fields = append(fields, k)
		}
		out = append(out, FontConflict{Seq: seq, Font: font, HasFont: hasFont, Fields: fields, HasField: isMap})
	}
	return out
}

func decodeCandidates(records []map[string]any) []FlowCandidate {
	var out []FlowCandidate
	for _, owner := range records {
		if owner["kind"] != "flow_candidate" {
			continue
		}
		cand := FlowCandidate{}
		hasStyled := false
		for _, value := range requireAs[[]any](fetchKey(owner, "items"), "an array") {
			item := requireAs[map[string]any](value, "an object")
			fi := FlowItem{}
			if rawStyle, ok := item["style"]; ok {
				hasStyled = true
				fi.HasStyle = true
				fi.RawStyle = rawStyle
				if id, isInt := rawStyle.(int64); isInt {
					fi.StyleID = id
				} else {
					fi.StyleID = -1
				}
			}
			cand.Items = append(cand.Items, fi)
		}
		if hasStyled {
			cand.Seq = requireAs[int64](fetchKey(owner, "seq"), "an integer")
		}
		out = append(out, cand)
	}
	return out
}

// DecodeOwnerEvents reads collector events used to resolve a direct font's flow owners.
func DecodeOwnerEvents(records []map[string]any) (_ []StreamEvent, err error) {
	defer stagefail.Recover(&err)
	return decodeOwnerEvents(records), nil
}

func decodeOwnerEvents(records []map[string]any) []StreamEvent {
	events := make([]StreamEvent, len(records))
	for i, row := range records {
		kind, _ := row["kind"].(string)
		subType, _ := row["type"].(string)
		entity, hasEntity := row["entity"]
		ev := StreamEvent{Kind: kind, SubType: subType, HasEntity: hasEntity, Entity: entity}
		if kind == "font" && subType == "unobserved" {
			font, hasFont := row["font"].(int64)
			name, hasName := row["font_name"].(string)
			size, hasSize := row["size_sp"].(int64)
			firstChar, hasChar := firstCharacter(row)
			ev.Unobserved = &UnobservedFontEvent{
				Font: font, FontName: name, SizeSP: size, FirstChar: firstChar, HasFirstChar: hasChar,
				HasFontSpec: hasFont && hasName && hasSize,
			}
		} else if kind == "flow_candidate" {
			cand := &FlowCandidate{Owner: fetchKey(row, "owner"), Role: fetchKey(row, "role")}
			for _, value := range requireAs[[]any](fetchKey(row, "items"), "an array") {
				item := requireAs[map[string]any](value, "an object")
				_, hasStyle := item["style"]
				text, _ := item["text"].(string)
				cand.Items = append(cand.Items, FlowItem{HasStyle: hasStyle, Text: text})
			}
			ev.Candidate = cand
		}
		events[i] = ev
	}
	return events
}

func firstCharacter(row map[string]any) (int64, bool) {
	if text, ok := row["first_text"].(string); ok {
		for _, character := range text {
			return int64(character), true
		}
	}
	character, ok := row["first_char"].(int64)
	return character, ok
}

func fetchKey(m map[string]any, key string) any {
	value, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return value
}

func requireAs[T any](value any, kind string) T {
	typed, ok := value.(T)
	if !ok {
		stagefail.Fail("expected %s, got %T", kind, value)
	}
	return typed
}

func hasAllKeys(m map[string]any, keys ...string) bool {
	if len(m) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}
