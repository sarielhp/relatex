package sourcealt

import "testing"

func TestSubFor(t *testing.T) {
	evidence := ReadRecords([]StreamRow{
		{Code: "graphic_alternative", HasUse: true, Use: 1, Alt: AltRecord{HasFigure: true, Figure: 1, Sub: 1}},
		{Code: "graphic_alternative", HasUse: true, Use: 2, Alt: AltRecord{HasFigure: true, Figure: 1, Sub: 2}},
		{Code: "graphic_alternative", HasUse: true, Use: 3, Alt: AltRecord{HasFigure: true, Figure: 1}},
		{Code: "picture_alternative", HasGraphic: true, Graphic: 7, Alt: AltRecord{HasFigure: true, Figure: 1, Sub: 2}},
	})
	cases := []struct {
		name         string
		evidence     *Evidence
		use, graphic any
		want         int64
	}{
		{"use sub 1", evidence, int64(1), nil, 1},
		{"use sub 2", evidence, int64(2), nil, 2},
		{"use no sub", evidence, int64(3), nil, 0},
		{"picture fallback", evidence, nil, int64(7), 2},
		{"unknown use falls to picture", evidence, int64(9), int64(7), 2},
		{"known use wins", evidence, int64(1), int64(7), 1},
		{"non-int use", evidence, "x", nil, 0},
		{"nil evidence", (*Evidence)(nil), int64(1), nil, 0},
	}
	for _, tc := range cases {
		if got := tc.evidence.SubFor(tc.use, tc.graphic); got != tc.want {
			t.Errorf("%s: SubFor(%v, %v) = %d, want %d", tc.name, tc.use, tc.graphic, got, tc.want)
		}
	}
}
