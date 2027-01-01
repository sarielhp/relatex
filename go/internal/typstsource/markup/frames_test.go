package markup

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func frameSpan(kind string, width, height int64) *paperdoc.Span {
	depth := int64(0)
	return &paperdoc.Span{Type: kind, WidthSP: &width, HeightSP: &height, DepthSP: &depth}
}

func TestFoldFrames(t *testing.T) {
	blank := " "
	space := &paperdoc.Span{Type: "text", Text: &blank}
	image := frameSpan("image", 9235853, 9235935)
	top, side := frameSpan("rule", 9288281, 26214), frameSpan("rule", 26214, 9262149)
	caption := "(a) First"
	text := &paperdoc.Span{Type: "text", Text: &caption}
	for _, spans := range [][]*paperdoc.Span{
		{image, top, side, space, side, top, text},
		{top, side, image, space, side, top, text},
	} {
		folded := FoldFrames(spans)
		if len(folded) != 2 || folded[1] != text || *folded[0].WidthSP != 9288281 || image.Extra != nil {
			t.Fatalf("FoldFrames = %+v, image %+v", folded, image)
		}
		frame, ok := FrameOf(folded[0])
		if got, want := frame.Around("width: 9pt", "P"), "#box(width: 9pt, stroke: 0.4pt, inset: 0.2pt)[P]"; !ok || got != want {
			t.Errorf("Around = %q, want %q", got, want)
		}
	}
	far := frameSpan("rule", 26214, 19262149)
	for name, spans := range map[string][]*paperdoc.Span{
		"no rules":           {image, text},
		"an open frame":      {image, top, side, side, text},
		"sides far too tall": {image, top, far, far, top},
		"no image":           {text, top, side, side, top},
		"rules above it":     {top, side, side, top, image},
	} {
		if got := FoldFrames(spans); len(got) != len(spans) {
			t.Errorf("%s was read as a frame", name)
		}
	}
}
