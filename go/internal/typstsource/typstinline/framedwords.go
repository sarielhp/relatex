package typstinline

import (
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// frameSep is LaTeX's \fboxsep.
const frameSep = "3pt"

// framedWords is an \fbox in a line of text: a box with the frame's line, whose words stand on the line of the text beside it.
func framedWords(ctx *core.Ctx, env core.Env, spans []*paperdoc.Span, frame paperdoc.WordFrame, fill, ownerID string) string {
	line := spans[frame.Top]
	stroke := strtext.FormatPoints(geometry.SPToBP(float64(*line.HeightSP + *line.DepthSP)))
	if ink := markup.SpanInk(strtext.PtrText(line.Color)); ink != "" {
		stroke += " + rgb(" + strtext.TypstString(ink) + ")"
	}
	words := strings.TrimSpace(Inline(ctx, env, spans[frame.Left+1:frame.Right], ownerID, 0))
	if fill != "" {
		stroke += ", fill: rgb(" + strtext.TypstString(fill) + ")"
	}
	return "#box(stroke: " + stroke + ", inset: " + frameSep + ")[" + words + "]"
}
