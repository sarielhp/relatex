package textstyle

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// Catalog maps a font id to its observed style.
type Catalog map[int64]map[string]any

// NewCatalog is TextStyle.catalog(records).
func NewCatalog(records []map[string]any) Catalog {
	styles, err := stylemodel.DecodeCatalog(records)
	if err != nil {
		stagefail.Fail("%s", err.Error())
	}
	raw := make(Catalog, len(styles))
	for id, style := range styles {
		raw[id] = stylemodel.StyleToMap(style)
	}
	return raw
}

// DecodeCatalog reads the observed font declarations into typed styles.
func DecodeCatalog(records []map[string]any) (map[int64]stylemodel.Style, error) {
	return stylemodel.DecodeCatalog(records)
}

// DecodeOwnerEvents reads collector events used to resolve a direct font's flow owners.
func DecodeOwnerEvents(records []map[string]any) ([]StreamEvent, error) {
	return stylemodel.DecodeOwnerEvents(records)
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
	events, err := stylemodel.DecodeOwnerEvents(records)
	if err != nil {
		stagefail.Fail("%s", err.Error())
	}
	resolved := ResolveUnobservedOwners(events, catalog.typed())
	out := make(map[any]map[string]any, len(resolved))
	for owner, style := range resolved {
		out[owner] = stylemodel.StyleToMap(style)
	}
	return out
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
