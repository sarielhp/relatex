package typstinline

import (
	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// groundsOfWords are the grounds the spans of a line of text stand on, nil where it paints none (\colorbox).
func groundsOfWords(ctx *core.Ctx, env core.Env, spans []*paperdoc.Span) []string {
	if env.TableDepth > 0 {
		return nil
	}
	for index := range spans {
		if _, ok := contrast.WordGroundAt(ctx.Doc.Document, spans, index); ok {
			return contrast.BehindSpans(spans)
		}
	}
	return nil
}

// wordGround is the ground of the words behind it, drawn where it is printed: the words do not move. Typst's text has the size of print. A frame
// around the words has the ground itself (groundBefore).
func wordGround(ctx *core.Ctx, env core.Env, spans []*paperdoc.Span, index int) (string, bool) {
	if env.TableDepth > 0 {
		return "", false
	}
	ground, ok := contrast.WordGroundAt(ctx.Doc.Document, spans, index)
	if !ok || ground.Framed {
		return "", false
	}
	span := spans[index]
	points := func(sp int64) string { return strtext.FormatPoints(geometry.SPToBP(float64(sp))) }
	return "#box(width: 0pt, height: 0pt, place(dx: -" + points(ground.RoomSP) + ", dy: -" + points(*span.HeightSP) + ", rect(width: " + points(*span.WidthSP) +
		", height: " + points(*span.HeightSP+*span.DepthSP) + ", fill: rgb(" + strtext.TypstString(*span.Color) + "))))#sym.wj;", true
}

// groundBefore is the ground of the words in the frame at index, "" for none.
func groundBefore(ctx *core.Ctx, env core.Env, spans []*paperdoc.Span, index int) string {
	for before := index - 1; before >= 0 && env.TableDepth == 0; before-- {
		if ground, ok := contrast.WordGroundAt(ctx.Doc.Document, spans, before); ok && ground.Framed {
			return *spans[before].Color
		}
		if spans[before].Type != "text" || !paperdoc.BlankSpan(spans[before]) {
			break
		}
	}
	return ""
}
