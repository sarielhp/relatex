package markup

import (
	"maps"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

const (
	// maxFrameSepPt is the largest space between a picture and the frame around it (\fboxsep is 3 pt).
	maxFrameSepPt = 12.0
	// pictureFrame is the extra field in which FoldFrames records an image span's frame.
	pictureFrame = "picture_frame"
)

// PictureFrame is the frame an \fbox draws around a picture: its line and the space inside it, in points.
type PictureFrame struct{ Line, Sep float64 }

// FoldFrames is spans with every framed picture as one image span of the frame's size, which records the frame: the
// frame's four rules are no lines of their own (papers2/0358 Fig. 11). The spans given stay as they are.
func FoldFrames(spans []*paperdoc.Span) []*paperdoc.Span {
	out := make([]*paperdoc.Span, 0, len(spans))
	for index := 0; index < len(spans); index++ {
		image, next, ok := framedPicture(spans, index)
		if !ok {
			out = append(out, spans[index])
			continue
		}
		out = append(out, image)
		index = next - 1
	}
	return out
}

// FrameOf is the frame FoldFrames recorded for an image span.
func FrameOf(span *paperdoc.Span) (PictureFrame, bool) {
	frame, ok := span.Extra[pictureFrame].(PictureFrame)
	return frame, ok
}

// Around is the framed picture's markup: a box of those size arguments around a picture that fills it.
func (f PictureFrame) Around(size, picture string) string {
	return "#box(" + size + ", stroke: " + strtext.FormatPoints(f.Line) + ", inset: " + strtext.FormatPoints(f.Sep+float64(f.Line/2)) + ")[" + picture + "]"
}

// framedPicture is the image span of the frame's size for a picture and its frame that begin at spans[at], and the
// index after them: the frame's rules are recorded top, left, right, bottom, with the picture before them or, where
// it was painted, between the two sides; blank text among them is dropped.
func framedPicture(spans []*paperdoc.Span, at int) (*paperdoc.Span, int, bool) {
	picture, rules, next := pictureAndRules(spans, at)
	if picture == nil || len(rules) < 4 {
		return nil, 0, false
	}
	top, left, right, bottom := rules[0], rules[1], rules[2], rules[3]
	line := *top.HeightSP + *top.DepthSP
	if !sameRule(top, bottom) || !sameRule(left, right) || *left.WidthSP != line {
		return nil, 0, false
	}
	sep := geometry.SPToBP(float64(*top.WidthSP-*picture.WidthSP-2*line)) / 2
	tall := geometry.SPToBP(float64(*left.HeightSP + *left.DepthSP - *picture.HeightSP))
	if sep < -1 || sep > maxFrameSepPt || tall < -1 || tall > 2*maxFrameSepPt+2 {
		return nil, 0, false
	}
	framed := *picture
	framed.WidthSP, framed.HeightSP = top.WidthSP, left.HeightSP
	framed.Extra = maps.Clone(framed.Extra)
	if framed.Extra == nil {
		framed.Extra = map[string]any{}
	}
	framed.Extra[pictureFrame] = PictureFrame{Line: geometry.SPToBP(float64(line)), Sep: max(sep, 0)}
	return &framed, next, true
}

// pictureAndRules is the one sized image and the uncoloured rules, at most a frame's four, that stand from spans[at] on
// with only blank text between, and the index after them; no image when it stands neither first nor third.
func pictureAndRules(spans []*paperdoc.Span, at int) (*paperdoc.Span, []*paperdoc.Span, int) {
	var picture *paperdoc.Span
	rules := []*paperdoc.Span{}
	next := at
	for ; next < len(spans) && (picture == nil || len(rules) < 4); next++ {
		span := spans[next]
		switch {
		case span == nil:
			return picture, rules, next
		case next > at && blankText(span):
		case picture == nil && sizedImage(span) && (len(rules) == 0 || len(rules) == 2):
			picture = span
		case len(rules) < 4 && DrawnRule(span) && contrast.FillOfSpan(span) == "":
			rules = append(rules, span)
		default:
			return picture, rules, next
		}
	}
	return picture, rules, next
}

func sizedImage(span *paperdoc.Span) bool {
	return span.Type == "image" && span.WidthSP != nil && span.HeightSP != nil
}

func sameRule(one, other *paperdoc.Span) bool {
	return *one.WidthSP == *other.WidthSP && *one.HeightSP == *other.HeightSP && *one.DepthSP == *other.DepthSP
}

func blankText(span *paperdoc.Span) bool {
	return span.Type == "text" && !span.LineBreak && strings.TrimSpace(strtext.PtrText(span.Text)) == ""
}
