package paperdoc

import "testing"

func TestWordFrameAt(t *testing.T) {
	rule := func(width, height int64) *Span {
		none := int64(0)
		return &Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &none}
	}
	text := func(words string) *Span { return &Span{Type: "text", Text: &words} }
	const pt = 65536
	across, upright := rule(30*pt, 26214), rule(26214, 14*pt)
	if frame, ok := WordFrameAt([]*Span{across, text(" "), upright, text("a"), text(" "), upright, across}, 0); !ok || frame != (WordFrame{0, 2, 5, 6}) {
		t.Errorf("frame %+v %v", frame, ok)
	}
	if frame, ok := LateWordFrame([]*Span{text("a"), across, upright, text(" "), upright, across}, 1); !ok || frame != (WordFrame{1, 2, 4, 5}) {
		t.Errorf("late frame %+v %v", frame, ok)
	}
	tall := rule(26214, 40*pt)
	for name, content := range map[string][]*Span{
		"nothing inside":  {across, upright, text(" "), upright, across},
		"another width":   {across, upright, text("a"), upright, rule(31*pt, 26214)},
		"several lines":   {across, tall, text("a"), tall, across},
		"a break inside":  {across, upright, text("a"), {Type: "text", LineBreak: true}, upright, across},
		"no closing rule": {across, upright, text("a"), upright},
	} {
		if frame, ok := WordFrameAt(content, 0); ok {
			t.Errorf("%s: %+v", name, frame)
		}
	}
}
