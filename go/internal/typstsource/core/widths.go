package core

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// PanelWidths caches two widths the panels construct derives from the document once per export: the reference
// width a minipage row is measured against and the widest recorded image. Zero means not computed yet.
type PanelWidths struct {
	MiniRef, WidestImg float64
}

// MiniContainerWidth is the width a minipage's content fits in, in env (preferring the recorded
// TeX float container width, else the wide/column width on the page setup).
func (c *Ctx) MiniContainerWidth(env Env) float64 {
	if env.FloatWidthPt > 0 {
		if textWidth := c.TextWidthPt(); textWidth > 0 {
			return min(env.FloatWidthPt, textWidth)
		}
		return env.FloatWidthPt
	}
	return c.Page.MiniContainerWidth(env.Wide)
}

// ImageWidthPt is an image's recorded width in points, the width image() sets it at fitted to the text width.
func (c *Ctx) ImageWidthPt(span *paperdoc.Span) float64 {
	if span.WidthSP == nil {
		markup.LookupFail(fmt.Sprintf("key not found: %q", "width_sp"))
	}
	width := strtext.RubyRound(geometry.SPToBP(float64(int(*span.WidthSP))))
	return min(width, c.TextWidthPt())
}
