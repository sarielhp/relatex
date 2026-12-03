package textstyle

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// Catalog maps a font id to its observed style.
type Catalog map[int64]map[string]any

// NewCatalog is TextStyle.catalog(records).
func NewCatalog(records []map[string]any) Catalog {
	_, raw := decodeCatalog(records)
	return raw
}

// DecodeCatalog reads the observed font declarations into typed styles.
func DecodeCatalog(records []map[string]any) (_ map[int64]stylemodel.Style, err error) {
	defer stagefail.Recover(&err)
	styles, _ := decodeCatalog(records)
	return styles, nil
}

func decodeCatalog(records []map[string]any) (map[int64]stylemodel.Style, Catalog) {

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
	rawStyles := map[int64]map[string]any{}
	for _, row := range rows {
		styleMap := stylemodel.Validate(fetchKey(row, "style"))
		font, isInt := row["font"].(int64)
		fontID, isFontID := styleMap["font_id"].(int64)
		_, seen := rawStyles[font]
		if !hasAllKeys(row, "seq", "kind", "type", "source", "font", "style") || row["source"] != "nfss-selectfont" ||
			!isInt || !isFontID || font != fontID || seen {
			stagefail.Fail("Invalid or duplicate text font declaration")
		}
		decoded, _ := stylemodel.DecodeStyle(styleMap)
		decls = append(decls, FontDecl{Seq: requireAs[int64](fetchKey(row, "seq"), "an integer"), Font: font, Style: decoded})
		rawStyles[font] = styleMap
	}
	conflicts := decodeConflicts(records)
	candidates := decodeCandidates(records)
	styles, err := BuildCatalog(decls, conflicts, candidates)
	if err != nil {
		stagefail.Fail("%s", err.Error())
	}
	return styles, rawStyles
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

// Has is whether the catalog declares font (the front matter's decorations ask it).
func (c Catalog) Has(font int64) bool {
	_, ok := c[font]
	return ok
}

// Runs is TextRuns(items, c, false): the front matter's styled decoration text.
func (c Catalog) Runs(items []any) []map[string]any { return TextRuns(items, c, false) }

// Style is catalog.fetch(id) { raise Failure, message }, for an item's style id.
func (c Catalog) Style(id any, message string) map[string]any {
	font, ok := id.(int64)
	style, found := c[font]
	if !ok || !found {
		stagefail.Fail("%s", message)
	}
	return style
}

// ItemStyle is item['style'] && catalog.fetch(item.fetch('style')) { raise Failure, message }:
// nil when the item has no style.
func (c Catalog) ItemStyle(item map[string]any, message string) map[string]any {
	id := item["style"]
	if id == nil || id == false {
		return nil
	}
	return c.Style(id, message)
}

func (c Catalog) typed() map[int64]stylemodel.Style {
	out := make(map[int64]stylemodel.Style, len(c))
	for id, m := range c {
		if decoded, ok := stylemodel.DecodeStyle(m); ok {
			out[id] = decoded
		}
	}
	return out
}

// UnobservedStyle supplies the face properties of a direct TeX font.
func UnobservedStyle(row map[string]any, catalog Catalog) map[string]any {
	font, fontOK := row["font"].(int64)
	name, nameOK := row["font_name"].(string)
	size, sizeOK := row["size_sp"].(int64)
	if !fontOK || !nameOK || !sizeOK {
		return nil
	}
	style, ok := InferUnobservedStyle(font, name, size, catalog.typed())
	if !ok {
		return nil
	}
	return stylemodel.StyleToMap(style)
}

// TextRuns is TextStyle.text_runs: consecutive items of one style joined into text runs.
func TextRuns(items []any, catalog Catalog, trim bool) []map[string]any {
	typedItems := make([]FlowItem, len(items))
	for i, value := range items {
		item := requireAs[map[string]any](value, "an object")
		fi := FlowItem{
			Space: requireAs[string](fetchKey(item, "space"), "a string"),
			Text:  requireAs[string](fetchKey(item, "text"), "a string"),
		}
		if id := item["style"]; id != nil && id != false {
			fi.HasStyle = true
			if font, ok := id.(int64); ok {
				fi.StyleID = font
			} else {
				stagefail.Fail("Undeclared cell text font")
			}
		}
		typedItems[i] = fi
	}
	runs, err := MergeTextRuns(typedItems, catalog.typed(), trim)
	if err != nil {
		stagefail.Fail("%s", err.Error())
	}
	out := make([]map[string]any, len(runs))
	for i, run := range runs {
		m := map[string]any{"type": "text", "text": run.Text}
		if run.Style != nil {
			m["style"] = catalog[run.Style.FontID]
		}
		out[i] = m
	}
	return out
}

// UnobservedOwnerStyles is the style of a direct TeX font (\font\x=cmti10) for each flow owner
// that prints it.
func UnobservedOwnerStyles(records []map[string]any, catalog Catalog) map[any]map[string]any {
	events := decodeOwnerEvents(records)
	resolved := ResolveUnobservedOwners(events, catalog.typed())
	out := make(map[any]map[string]any, len(resolved))
	for owner, style := range resolved {
		out[owner] = stylemodel.StyleToMap(style)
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
