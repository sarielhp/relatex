package contrast

import "github.com/sarielhp/relatex/internal/paperdoc"

const (
	// mostWordGround is the highest ground of words in a line, in sp: 24 pt.
	mostWordGround = 24 << 16
	// wordRoom is LaTeX's \fboxsep in sp, the room of the ground beside its words, which TeX's record does not have.
	wordRoom = 3 << 16
)

// WordGround is the ground of some words in a line (\colorbox).
type WordGround struct {
	// TextSP is the size of the text the words stand in.
	TextSP int64
	// RoomSP is how far the ground reaches out before the words, 0 where a frame stands around them (Framed): that has the room.
	RoomSP int64
	Framed bool
}

// WordGroundAt is the ground of words that the span at index paints. One of half a line and more is a bar, a slide's title or a listing's line.
func WordGroundAt(doc *paperdoc.Document, content []*paperdoc.Span, index int) (WordGround, bool) {
	span := content[index]
	if doc == nil || FillOfSpan(span) == "" {
		return WordGround{}, false
	}
	geometry := doc.PageGeometry
	if span.WidthSP == nil || span.HeightSP == nil || span.DepthSP == nil || *span.HeightSP+*span.DepthSP > mostWordGround ||
		geometry == nil || geometry.TextWidthSP == nil || 2**span.WidthSP > *geometry.TextWidthSP || geometry.Beamer != nil && *geometry.Beamer {
		return WordGround{}, false
	}
	words := map[int64]int{}
	next := -1
	most := int64(0)
	for at, other := range content {
		if other == nil || other.Type == "text" && paperdoc.BlankSpan(other) {
			continue
		}
		if at > index && next < 0 {
			next = at
		}
		if size := paperdoc.TextSize(other); size > 0 {
			words[size] += len(*other.Text)
			if words[size] > words[most] {
				most = size
			}
		}
	}
	if most == 0 || next < 0 {
		return WordGround{}, false
	}
	// The ground reaches as far below its words as beside them.
	ground := WordGround{TextSP: most, RoomSP: min(wordRoom, max(*span.DepthSP, 0))}
	if _, framed := paperdoc.WordFrameAt(content, next); framed {
		ground.RoomSP, ground.Framed = 0, true
	}
	return ground, true
}
