package front

import (
	"math"
	"slices"
	"strconv"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/code"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// DominantSizePt is the most-carried recorded span size in pt and its share of the text runes;
// no span records a size, or none carries text, gives no size.
func DominantSizePt(spans []*paperdoc.Span) (float64, bool) {
	counts := map[int64]int{}
	total, best := 0, 0
	var bestSize int64
	for _, span := range spans {
		if span.Type != "text" || span.Style == nil || span.Style.SizeSP == nil {
			continue
		}
		runes := strtext.Size(strtext.PtrText(span.Text))
		total += runes
		counts[*span.Style.SizeSP] += runes
		if counts[*span.Style.SizeSP] > best {
			best, bestSize = counts[*span.Style.SizeSP], *span.Style.SizeSP
		}
	}
	if total == 0 {
		return 0, false
	}
	return float64(bestSize) / 65536, true
}

// PtText formats a recorded size as a Typst length ("9pt", "10.9pt").
func PtText(pt float64) string {
	return strconv.FormatFloat(math.Round(pt*100)/100, 'f', -1, 64) + "pt"
}

// frontSmallPrintSize: the recorded size of front small print before the first numbered heading
// (an acmart "ACM Reference Format:" block: its label and citation at 8pt), when one size carries
// at least four fifths of the paragraph's text. The abstract itself is sized by its wrapper.
func frontSmallPrintSize(ctx *core.Ctx, node *paperdoc.Node) (float64, bool) {
	if ctx.Doc.Document == nil || slices.Contains(fm(ctx).abstractBlocks, node.ID) {
		return 0, false
	}
	order := ctx.Doc.Document.BlockOrder
	if len(order) == 0 {
		order = ctx.Doc.Document.MainBlockOrder
	}
	if !beforeHeadings(ctx, order)[node.ID] {
		return 0, false
	}
	pt, ok := DominantSizePt(markup.BlockSpans(node))
	if !ok || !BelowBodySize(ctx, pt) {
		return 0, false
	}
	total, best := 0, 0
	counts := map[int64]int{}
	for _, span := range markup.BlockSpans(node) {
		if span.Type != "text" {
			continue
		}
		runes := strtext.Size(strtext.PtrText(span.Text))
		total += runes
		if span.Style != nil && span.Style.SizeSP != nil {
			sp := *span.Style.SizeSP
			counts[sp] += runes
			if counts[sp] > best {
				best = counts[sp]
			}
		}
	}
	if total == 0 || best*5 < total*4 {
		return 0, false
	}
	return pt, true
}

// SmallPrint is a block-level front paragraph at a recorded small size, set in a scoped size rule.
// Only block-order paragraphs come here: a footnote or caption paragraph sits in its own
// container, whose size Typst sets. In a page-wide float the block takes the float's width: a block of its own
// there is as wide as its text, and a centred line stands at the left (papers3/0670).
func SmallPrint(ctx *core.Ctx, env core.Env, node *paperdoc.Node, text string) string {
	if pt, ok := frontSmallPrintSize(ctx, node); ok && env.NoteDepth == 0 && text != "" && !code.AlgorithmParagraph(env, node) {
		open := "#block["
		if env.PageFloat {
			open = "#block(width: 100%)["
		}
		return open + "#set text(size: " + PtText(pt) + ")\n" + text + "]"
	}
	return text
}

// BelowBodySize reports a recorded size clearly under the document's own base size (the page setup's
// normalsize), the only size a front paragraph needs its own #set for.
func BelowBodySize(ctx *core.Ctx, pt float64) bool { return pt < baseTextSize(ctx)-sizeStep }

// sizeStep: two sizes this close, in points, are one.
const sizeStep = 0.4

// baseTextSize: the document's normalsize in points.
func baseTextSize(ctx *core.Ctx) float64 {
	base := ctx.Page.TextSize
	if base <= 0 {
		base = pagesetup.DocumentTextSize(ctx.Doc.Document)
	}
	if base <= 0 {
		base = pagesetup.DefaultTextSizePt
	}
	return base
}
