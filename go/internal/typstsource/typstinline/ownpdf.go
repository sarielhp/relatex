package typstinline

import (
	"bytes"
	"reflect"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

// ownPDF is a picture's own PDF, set in place of its SVG when the SVG carries a text layer: its text names web fonts
// Typst does not have, and set in a fallback face its words break apart ("bus hel" for bushel). The PDF draws the
// glyphs it embeds. Only an uncropped first page stands for the SVG.
func ownPDF(figure *mediamodel.MediaAsset, shown mediamodel.Representation, placement map[string]any) (mediamodel.Representation, bool) {
	if shown.MIMEType != "image/svg+xml" || !wholeFirstPage(placement) {
		return shown, false
	}
	original := figure.RepresentationFor("original", nil)
	if original.MIMEType != "application/pdf" || !bytes.Contains(figure.BytesTyped(shown), []byte("<text")) {
		return shown, false
	}
	return original, true
}

func wholeFirstPage(placement map[string]any) bool {
	if placement == nil || placement["clip"] != false {
		return false
	}
	if operations, ok := placement["operations"].([]any); !ok || len(operations) != 0 {
		return false
	}
	if page, ok := canonjson.AsNumber(placement["page"]); !ok || page != 1 {
		return false
	}
	return identity(placement["matrix"]) && reflect.DeepEqual(numbers(placement["source_box_bp"]), numbers(placement["viewport_bp"]))
}

func identity(matrix any) bool {
	return reflect.DeepEqual(numbers(matrix), []float64{1, 0, 0, 1, 0, 0})
}

func numbers(value any) []float64 {
	list, _ := value.([]any)
	out := make([]float64, 0, len(list))
	for _, item := range list {
		number, ok := canonjson.AsNumber(item)
		if !ok {
			return nil
		}
		out = append(out, number)
	}
	return out
}
