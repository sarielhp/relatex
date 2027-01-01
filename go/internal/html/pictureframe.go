package html

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// framedPictureCSS lets a picture fill its frame: it stands on no line of text, whose descenders would leave room below it, and
// the frame is an outline, as a browser draws a border of .4pt a whole pixel wide and would take the rest from a picture in a
// column as wide as the print.
const framedPictureCSS = `[data-frame][data-frame-picture] { border-width: 0; outline: .4pt solid; }
[data-frame-picture][data-align="center"] { margin-inline: auto; }
[data-frame-picture][data-align="right"] { margin-left: auto; }
[data-frame-picture] > img { display: block; }
[data-frame-picture] > [data-kind="text"] { display: none; }
`

// pictureRoomIn is the room the print leaves between a frame and the one picture in it, beside the picture and above or below it,
// in sp: \fboxsep, which a paper with frames right around its pictures sets to nothing. The frame's own rules give it: the
// horizontal ones span the picture, the room and both strokes, the vertical ones the picture and the room.
func pictureRoomIn(content []*paperdoc.Span, rules []int) (beside, above float64, ok bool) {
	var picture *paperdoc.Span
	for _, span := range content {
		switch {
		case blankSpan(span) || span == nil || span.Type == "rule":
		case span.Type == "image" && picture == nil:
			picture = span
		default:
			return 0, 0, false
		}
	}
	if picture == nil {
		return 0, 0, false
	}
	across, _, _ := ruleSize(content[rules[0]])
	stroke, tall, _ := ruleSize(content[rules[1]])
	beside = (across - 2*stroke - spanDim(picture.WidthSP, picture.Extra, "width_sp")) / 2
	above = (tall - spanDim(picture.HeightSP, picture.Extra, "height_sp") - spanDim(picture.DepthSP, picture.Extra, "depth_sp")) / 2
	return beside, above, beside >= 0 && above >= 0
}

// framedPicture gives the paragraph of a framed picture the printed room around it.
func framedPicture(markup string, frame ruleFrame) string {
	if frame.room == nil {
		return markup
	}
	style := fmt.Sprintf("padding:%.2fpt %.2fpt", geometry.SPToBP(frame.room[1]), geometry.SPToBP(frame.room[0]))
	return placedInGrid(addOpeningAttr(markup, "<p ", "data-frame-picture"), style)
}
