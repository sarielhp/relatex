// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestAPicturePrintedLargerThanItsBoxHasThePlaceOfTheBox(t *testing.T) {
	const pt = 65536
	width, height := int64(250*pt), int64(200*pt)
	picture := func(clip bool) *paperdoc.Span {
		return &paperdoc.Span{Type: "image", WidthSP: &width, HeightSP: &height,
			Placement: map[string]any{"clip": clip, "matrix": []any{0.5, 0.0, 0.0, 0.5, 0.0, -10.0}}}
	}
	printed := []int64{180 * pt, 400 * pt, 448 * pt, 610 * pt}
	runs := pictureRuns([]*paperdoc.Span{picture(false)}, []picturePage{{}, {printed}})
	if len(runs) != 1 || runs[0].page != 1 || runs[0].left != 180*pt || runs[0].boxes[0][2]-runs[0].boxes[0][0] != width {
		t.Errorf("places %+v", runs)
	}
	if runs := pictureRuns([]*paperdoc.Span{picture(true)}, []picturePage{{printed}}); len(runs) != 0 {
		t.Errorf("a clipped picture is found: %+v", runs)
	}
	if runs := pictureRuns([]*paperdoc.Span{picture(false)}, []picturePage{{printed}, {printed}}); len(runs) != 0 {
		t.Errorf("one of two boxes is taken: %+v", runs)
	}
}
