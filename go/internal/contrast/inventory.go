package contrast

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Restore is a browser inventory measured in the light palette with each recorded adjusted ink
// read as the PDF ink it stands for, so the paint checks compare the PDF's colours: a colour the
// record does not name is compared as observed. The record must be the one the document's inks
// give (Adjustments); any other record fails.
func Restore(inventory, document map[string]any) map[string]any {
	return RestoreDocument(inventory, paperdoc.FromMap(document))
}

// RestoreDocument is Restore on a typed paper document.
func RestoreDocument(inventory map[string]any, doc *paperdoc.Document) map[string]any {
	if !canonjson.Equal(doc.Extra[Field], nilIfEmpty(AdjustmentsOf(doc))) {
		stagefail.Fail("Ink adjustments differ from the document's inks")
	}
	record, ok := doc.Extra[Field].(map[string]any)
	if !ok {
		return inventory
	}
	rawItems, hasItems := record["items"]
	if !hasItems {
		stagefail.LookupFail("items")
	}
	items, ok := rawItems.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", rawItems)
	}
	originals := map[string]string{}
	for _, value := range items {
		entry, isMap := value.(map[string]any)
		if !isMap {
			stagefail.Fail("expected an object, got %T", value)
		}
		ink := stringKey(entry, "ink")
		adjusted := stringKey(entry, "adjusted")
		originals[adjusted] = ink
		originals[cssRGB(adjusted)] = cssRGB(ink)
	}
	restored, ok := restore(inventory, originals).(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", restored)
	}
	return restored
}

func stringKey(m map[string]any, key string) string {
	raw, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	text, ok := raw.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", raw)
	}
	return text
}

func round2(value float64) float64 { return rubynum.Round(value, 2) }

func docTextPaint(document map[string]any) *paperdoc.Document {
	if document == nil {
		return nil
	}
	return &paperdoc.Document{Extra: map[string]any{"text_paint": document["text_paint"]}}
}

// DocumentBackdrops are the document's recorded backdrops; nil when it has none.
func DocumentBackdrops(document map[string]any) Backdrops {
	return DocumentBackdropsOf(docTextPaint(document))
}

// Of is Backdrops.OfSpan on a raw span map.
func (b Backdrops) Of(span map[string]any) string { return b.OfSpan(paperdoc.SpanFromMap(span)) }

// Inks is InksOf on a raw document map.
func Inks(document map[string]any) map[string][]string { return InksOf(paperdoc.FromMap(document)) }

// Adjustments is AdjustmentsOf on a raw document map.
func Adjustments(document map[string]any) map[string]any {
	return AdjustmentsOf(paperdoc.FromMap(document))
}

// Recorded is RecordedOf on a raw document map.
func Recorded(document map[string]any) map[string]string {
	return RecordedOf(paperdoc.FromMap(document))
}

// FillOf is FillOfSpan on a raw span map.
func FillOf(span map[string]any) string { return FillOfSpan(paperdoc.SpanFromMap(span)) }

// Behind is BehindSpans on a raw content slice.
func Behind(content []any) []string { return BehindOn(content, "", nil) }

// BehindOn is BehindSpansOn on a raw content slice.
func BehindOn(content []any, base string, backdrops Backdrops) []string {
	spans := make([]*paperdoc.Span, len(content))
	for index, value := range content {
		m, ok := value.(map[string]any)
		if !ok {
			stagefail.Fail("expected an object, got %T", value)
		}
		spans[index] = paperdoc.SpanFromMap(m)
	}
	return BehindSpansOn(spans, base, backdrops)
}

// CellFill is CellFillOf on a raw cell map.
func CellFill(cell map[string]any) string { return CellFillOf(paperdoc.CellFromMap(cell)) }

// CellBoxes is CellBoxesOf on a raw grid map.
func CellBoxes(grid map[string]any) map[string]string { return CellBoxesOf(paperdoc.GridFromMap(grid)) }

// Canvas is CanvasOf on a raw document map.
func Canvas(document map[string]any) string { return CanvasOf(docTextPaint(document)) }

// Fills is FillsOfDocument on a raw document map.
func Fills(document map[string]any) []string { return FillsOfDocument(paperdoc.FromMap(document)) }

// Hidden is HiddenOf on a raw document map.
func Hidden(document map[string]any) map[string]bool { return HiddenOf(paperdoc.FromMap(document)) }

func nilIfEmpty(record map[string]any) any {
	if record == nil {
		return nil
	}
	return record
}

// restore walks the inventory: the colour fields (color, background, run_colors) are restored.
func restore(value any, originals map[string]string) any {
	switch typed := value.(type) {
	case map[string]any:
		result := map[string]any{}
		for key, field := range typed {
			result[key] = restoreField(key, field, originals)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for index, item := range typed {
			result[index] = restore(item, originals)
		}
		return result
	}
	return value
}

func restoreField(key string, field any, originals map[string]string) any {
	switch key {
	case "color", "background":
		if text, ok := field.(string); ok {
			return original(text, originals)
		}
	case "run_colors":
		if list, ok := field.([]any); ok {
			result := make([]any, len(list))
			for index, item := range list {
				result[index] = item
				if text, isText := item.(string); isText {
					result[index] = original(text, originals)
				}
			}
			return result
		}
	}
	return restore(field, originals)
}

func original(color string, originals map[string]string) string {
	if ink, ok := originals[color]; ok {
		return ink
	}
	return color
}

// cssRGB is how the browser reports a #rrggbb colour it computed.
func cssRGB(hex string) string {
	color, ok := Parse(hex)
	if !ok {
		return hex
	}
	bytes := color.bytes()
	return fmt.Sprintf("rgb(%d, %d, %d)", bytes[0], bytes[1], bytes[2])
}
