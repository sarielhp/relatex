package media

import "testing"

// xfig is a drawing (context 1) and the labels (context 2) directly after it, the labels hanging 5 units left.
func xfig() (*Rendered, Sheet) {
	rendered := NewRenderedTyped(nil)
	rendered.boxes[pictureKey{1, 1}] = []int64{1000000, 1000000, 9000000, 5000000}
	rendered.boxes[pictureKey{2, 1}] = []int64{500000, 1000000, 9000000, 5000000}
	rendered.follows = map[any][]any{1: {2}}
	// The frame's y runs down from the top of a page 10000000 high.
	sheet := Sheet{Height: 10000000, Frames: [][]int64{{1000000, 5000000, 9000000, 9000000}},
		Lettered: map[string]bool{"2": true}}
	return rendered, sheet
}

func TestADrawingAndItsLabelsAreOneFigure(t *testing.T) {
	rendered, sheet := xfig()
	rendered.Overlay(map[string]Sheet{"1": sheet})
	span, _ := rendered.SpanTyped(1, 1, nil)
	if span == nil || span.RegionSP != [4]int64{500000, 1000000, 9000000, 5000000} {
		t.Fatalf("the drawing kept %v", span)
	}
	if rendered.PendingTyped(2, 1) {
		t.Error("the labels are pending")
	}
	if span, inside := rendered.SpanTyped(2, 1, nil); span != nil || !inside {
		t.Errorf("the labels gave %v, inside %v", span, inside)
	}
}

func TestPicturesThatAreNoSuchPairStayTwo(t *testing.T) {
	changes := map[string]func(*Rendered, *Sheet){
		"not directly after":     func(r *Rendered, _ *Sheet) { r.follows = map[any][]any{1: {3}} },
		"no frame":               func(_ *Rendered, s *Sheet) { s.Frames = nil },
		"an unlike frame":        func(_ *Rendered, s *Sheet) { s.Frames = [][]int64{{1000000, 5000000, 8000000, 9000000}} },
		"labels without text":    func(_ *Rendered, s *Sheet) { s.Lettered = map[string]bool{} },
		"a drawing with text":    func(_ *Rendered, s *Sheet) { s.Lettered["1"] = true },
		"the frame outside them": func(r *Rendered, _ *Sheet) { r.boxes[pictureKey{2, 1}] = []int64{9500000, 0, 9900000, 1} },
	}
	for name, change := range changes {
		rendered, sheet := xfig()
		change(rendered, &sheet)
		rendered.Overlay(map[string]Sheet{"1": sheet})
		rendered.SpanTyped(1, 1, nil)
		if !rendered.PendingTyped(2, 1) {
			t.Errorf("%s: joined", name)
		}
	}
}
