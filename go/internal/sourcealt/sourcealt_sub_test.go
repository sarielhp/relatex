package sourcealt

import "testing"

func TestSubfigureAltsResolvePerSub(t *testing.T) {
	evidence := ReadRecords([]StreamRow{
		{Code: "graphic_alternative", HasUse: true, Use: 1, Alt: AltRecord{HasFigure: true, Figure: 1, Sub: 1}},
		{Code: "graphic_alternative", HasUse: true, Use: 2, Alt: AltRecord{HasFigure: true, Figure: 1, Sub: 2}},
		{Code: "graphic_alternative", HasUse: true, Use: 3, Alt: AltRecord{HasFigure: true, Figure: 1}},
		{Code: "figure_alt", HasFigure: true, Figure: 1, Sub: 1, FigureAlt: FigureAltRecord{Alt: "A circle"}},
		{Code: "figure_alt", HasFigure: true, Figure: 1, Sub: 2, FigureAlt: FigureAltRecord{Alt: "A box"}},
	})
	cases := []struct {
		use  int
		want Description
	}{
		{1, Description{Alt: "A circle", Macro: true}},
		{2, Description{Alt: "A box", Macro: true}},
	}
	for _, test := range cases {
		if got, ok := evidence.For(int64(test.use)); !ok || got != test.want {
			t.Fatalf("use %d: got (%+v, %v), want %+v", test.use, got, ok, test.want)
		}
	}
	if got, ok := evidence.For(int64(3)); ok {
		t.Fatalf("use 3: got (%+v, true), want no description", got)
	}
}

func TestFigureWideAltAppliesToEverySub(t *testing.T) {
	evidence := ReadRecords([]StreamRow{
		{Code: "figure_alt", HasFigure: true, Figure: 2, FigureAlt: FigureAltRecord{Alt: "Whole figure"}},
		{Code: "graphic_alternative", HasUse: true, Use: 1, Alt: AltRecord{HasFigure: true, Figure: 2, Sub: 1}},
		{Code: "graphic_alternative", HasUse: true, Use: 2, Alt: AltRecord{HasFigure: true, Figure: 2, Sub: 0}},
		{Code: "figure_alt", HasFigure: true, Figure: 4, FigureAlt: FigureAltRecord{Alt: "Shared figure wide"}},
		{Code: "figure_alt", HasFigure: true, Figure: 4, Sub: 1, FigureAlt: FigureAltRecord{Alt: "Own subfigure"}},
		{Code: "graphic_alternative", HasUse: true, Use: 3, Alt: AltRecord{HasFigure: true, Figure: 4, Sub: 1}},
	})
	cases := []struct {
		use  int
		want Description
	}{
		{1, Description{Alt: "Whole figure", Macro: true}},
		{2, Description{Alt: "Whole figure", Macro: true}},
		{3, Description{Alt: "Own subfigure", Macro: true}},
	}
	for _, test := range cases {
		if got, ok := evidence.For(int64(test.use)); !ok || got != test.want {
			t.Fatalf("use %d: got (%+v, %v), want %+v", test.use, got, ok, test.want)
		}
	}
}

func TestStreamWithoutSubUnchanged(t *testing.T) {
	evidence := ReadRecords([]StreamRow{
		{Code: "figure_alt", HasFigure: true, Figure: 3, FigureAlt: FigureAltRecord{Alt: "First figure text"}},
		{Code: "figure_alt", HasFigure: true, Figure: 3, FigureAlt: FigureAltRecord{Alt: "Later figure text"}},
		{Code: "graphic_alternative", HasUse: true, Use: 1, Alt: AltRecord{HasFigure: true, Figure: 3, Sub: 0}},
	})
	want := Description{Alt: "Later figure text", Macro: true}
	if got, ok := evidence.For(int64(1)); !ok || got != want {
		t.Fatalf("got (%+v, %v), want %+v", got, ok, want)
	}
}
