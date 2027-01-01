package stream

import (
	"slices"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func validateGraphicAdapter(header, record map[string]any) {
	item := flowHasItem(record, func(slot map[string]any) bool { return slot["type"] == "image" })
	code := record["code"]
	event := (record["kind"] == "diagnostic" && slices.Contains([]any{"graphic_source", "graphic_use", "graphic_placement",
		"unsupported_graphic_source", "unsupported_graphic_transform", "graphic_alternative", "figure_description", "figure_alt",
		"picture_alternative", "graphic_origin", "description_macro"}, code)) ||
		(record["kind"] == "graphic" && record["type"] == "position")
	enabled := Enabled(header, "graphics-0.1") || Enabled(header, "graphics-0.2")
	if (item || event) && !enabled {
		stagefail.Fail("Graphic evidence without declared extension")
	}
}
