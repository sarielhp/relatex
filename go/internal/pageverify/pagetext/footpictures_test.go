// suite: unit
package pagetext

import "testing"

func TestAPictureOfTheFooterIsMatchedWithAPrintOfTheFirstPage(t *testing.T) {
	badge := [4]float64{300, 280, 343, 295}
	drawings := Drawings{1: {badge}, 2: {{0, 0, 200, 100}}}
	figure := []ShownPicture{{0, 0, 200, 100, ""}}
	for name, one := range map[string]struct {
		foot []ShownPicture
		left int
	}{
		"the badge at the end": {[]ShownPicture{{0, 900, 57, 20, ""}}, 0},
		"no badge":             {nil, 1},
		"another shape":        {[]ShownPicture{{0, 900, 20, 57, ""}}, 1},
	} {
		if found := pictureFindings(withoutFootPictures(drawings, one.foot), figure, nil); len(found) != one.left {
			t.Errorf("%s: %d findings, want %d: %v", name, len(found), one.left, found)
		}
	}
	if len(drawings[1]) != 1 {
		t.Error("the printed drawings changed")
	}
}
