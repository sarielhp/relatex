package typstinline

import (
	"regexp"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// displayedFormula is the opening tag of a formula on lines of its own.
var displayedFormula = regexp.MustCompile(`^<math\b[^>]*\bdisplay=["']block["']`)

func startsDisplay(ctx *core.Ctx, span *paperdoc.Span) bool {
	return span.Type == "math" && span.Node != nil && displayedFormula.MatchString(strtext.PtrText(ctx.Node(*span.Node).MathML))
}

// cellDisplay writes the formula at the index when it stands on lines of its own among the words of a table's cell (a program in a framed
// table): a line in the middle, with its number at the end. The words before and behind it ran into it. The index behind it follows.
func cellDisplay(ctx *core.Ctx, env core.Env, spans []*paperdoc.Span, index int, ownerID string, baseSize int) ([]run, int, bool) {
	span := spans[index]
	if env.TableDepth == 0 || !startsDisplay(ctx, span) {
		return nil, index, false
	}
	before, behind := index-1, skipBlankSpans(spans, index+1)
	for before >= 0 && blankTextSpan(spans[before]) {
		before--
	}
	if before < 0 && behind == len(spans) {
		return nil, index, false
	}
	runs := []run{}
	if before >= 0 && !spans[before].LineBreak {
		runs = append(runs, run{raw: true, text: ` \ `})
	}
	stretch := run{raw: true, text: "#h(1fr)"}
	runs = append(runs, stretch, inlineRun(ctx, env, span, ownerID, baseSize), run{raw: true, text: "#h(1fr) "})
	if behind < len(spans) && paperdoc.EquationNumber(spans[behind]) {
		runs = append(runs, inlineRun(ctx, env, spans[behind], ownerID, baseSize))
		behind = skipBlankSpans(spans, behind+1)
	}
	if behind < len(spans) && !spans[behind].LineBreak && !startsDisplay(ctx, spans[behind]) {
		runs = append(runs, run{raw: true, text: ` \ `})
	}
	return runs, behind, true
}
