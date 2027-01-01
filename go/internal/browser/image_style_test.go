package browser

import (
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// The check expects the style the HTML writes (html.Paper.imageSpan prints each size once to six
// places). 13114596 sp is exactly 265.8203125 px: printed once it is 265.820312, rounded first
// and printed after it was 265.820313 (fifth cohort 1262).
func TestImageStyleMatchesTheWriterOnATie(t *testing.T) {
	span := readImageSpan(map[string]any{"id": "n-0-image", "type": "image", "width_sp": int64(13_114_596), "height_sp": int64(8_698_150),
		"depth_sp": int64(0), "placement": map[string]any{}})
	written := "width:265.820312px;height:176.303178px;vertical-align:0.000000px"
	if got := imageStyle(span, stylemodel.DefaultBase); got != written {
		t.Fatalf("imageStyle = %q, the HTML writes %q", got, written)
	}
	validateImageSize(readImage(map[string]any{"style": written, "width": 265.8203125, "height": 176.303178}), span, stylemodel.DefaultBase)
}

func TestImageSizeRefusesInvalidGeometry(t *testing.T) {
	span := readImageSpan(map[string]any{"width_sp": int64(0), "height_sp": int64(0)})
	t.Run("missing height", func(t *testing.T) {
		image := readImage(map[string]any{"style": imageStyle(span, stylemodel.DefaultBase), "width": 0.0})
		defer expectPanicValue(t, stagefail.Failure{Message: `key not found: "height"`, Lookup: true})
		validateImageSize(image, span, stylemodel.DefaultBase)
	})
	t.Run("width mismatch", func(t *testing.T) {
		image := readImage(map[string]any{"style": imageStyle(span, stylemodel.DefaultBase), "width": 1.0, "height": 0.0})
		defer expectPanicValue(t, stagefail.Failure{Message: "Browser changed image display geometry"})
		validateImageSize(image, span, stylemodel.DefaultBase)
	})
}
