package typstfloats

import (
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// displayTextSizePt is the text size a float's displays were set at when it is smaller than the
// body's, else 0. A formula records no size of its own, so a \footnotesize float of displays
// (papers6/0519's rule tables) printed at the body size and ran off the page bottom; the size is
// the one carrying the most text among the float's parts, its caption apart.
func displayTextSizePt(ctx *core.Ctx, parts []*paperdoc.Node, skipID string) float64 {
	counts := map[int64]int64{}
	displays := false
	seen := map[string]bool{}
	var visit func(node *paperdoc.Node)
	visit = func(node *paperdoc.Node) {
		if node == nil || node.ID == skipID || node.Type == "float_caption" || seen[node.ID] {
			return
		}
		seen[node.ID] = true
		displays = displays || node.Type == "display_math"
		pagesetup.AddSpanSizes(counts, markup.FlattenSpans(node.Content))
		for _, id := range node.Children {
			visit(ctx.Node(id))
		}
	}
	for _, part := range parts {
		visit(part)
	}
	best := pagesetup.ModalSizeSP(counts)
	if !displays || best <= 0 {
		return 0
	}
	base := ctx.Page.TextSize
	if base <= 0 {
		base = pagesetup.DefaultTextSizePt
	}
	if size := strtext.RubyRound(geometry.SPToBP(float64(best))); size < base {
		return size
	}
	return 0
}
