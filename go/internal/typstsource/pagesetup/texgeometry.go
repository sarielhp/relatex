package pagesetup

import (
	"math"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

const oneInchBP = 72.0

func spToBPRounded(sp int64) float64 {
	return text.RubyRound(geometry.SPToBP(float64(sp)))
}

func spOptBP(sp *int64) float64 {
	if sp == nil {
		return 0
	}
	return geometry.SPToBP(float64(*sp))
}

// applyTeXGeometry overlays compiled TeX geometry observables onto setup. Class/option
// flags (tags_left, twoside, twocolumn/columnsep, beamer) are authoritative even when
// layout boxes are present; full page dimensions and margins are synthesized when no
// layout block was derived, and an overstated derived bottom margin (from pages that
// broke early) is clamped down to TeX's recorded \textheight margin.
func applyTeXGeometry(setup PageSetup, pg *paperdoc.PageGeometry, hasLayout, hasDocSize bool) PageSetup {
	if pg == nil {
		return setup
	}
	applyTeXFlags(&setup, pg, hasDocSize)
	if !hasLayout {
		applyTeXDimensions(&setup, pg)
	} else {
		applyTeXBottomMargin(&setup, pg)
	}
	return setup
}

// applyTeXBottomMargin replaces an overstated derived bottom margin with the
// margin implied by TeX's recorded \topmargin, \headheight, \headsep and
// \textheight. Sampled pages that end early (a short document or a column break
// before a tall supertabular) push the observed 98th-percentile bottom upward,
// shrinking Typst's column height below LaTeX's \textheight and spilling rows.
// It never raises the bottom margin (never shrinks the Typst text block), skips
// slides, and requires matching paper dimensions and sane margins.
func applyTeXBottomMargin(setup *PageSetup, pg *paperdoc.PageGeometry) {
	if pg.PaperWidthSP == nil || pg.PaperHeightSP == nil ||
		pg.TopMarginSP == nil || pg.TextHeightSP == nil || *pg.TextHeightSP <= 0 {
		return
	}
	if SlideSized(setup.Width, setup.Height) || (pg.Beamer != nil && *pg.Beamer) {
		return
	}
	texW := geometry.SPToBP(float64(*pg.PaperWidthSP))
	texH := geometry.SPToBP(float64(*pg.PaperHeightSP))
	if math.Abs(texW-setup.Width) > 2 || math.Abs(texH-setup.Height) > 2 {
		return
	}
	top := oneInchBP + spOptBP(pg.VOffsetSP) + geometry.SPToBP(float64(*pg.TopMarginSP)) +
		spOptBP(pg.HeadHeightSP) + spOptBP(pg.HeadSepSP)
	bottom := setup.Height - top - geometry.SPToBP(float64(*pg.TextHeightSP))
	if top < minDerivedMarginPt || bottom < minDerivedMarginPt || top+bottom >= setup.Height*0.75 {
		return
	}
	if setup.Bottom > bottom {
		setup.Bottom = text.RubyRound(bottom)
	}
}

func applyTeXFlags(setup *PageSetup, pg *paperdoc.PageGeometry, hasDocSize bool) {
	if pg.TagsLeft != nil {
		setup.TagsLeft = *pg.TagsLeft
	}
	applyColumnAndSideFlags(setup, pg)
	if setup.Pitch == 0 && pg.BaselineSkipSP != nil && *pg.BaselineSkipSP > 0 {
		setup.Pitch = spToBPRounded(*pg.BaselineSkipSP)
	}
	if !hasDocSize && pg.NormalSizeSP != nil && *pg.NormalSizeSP > 0 {
		setup.TextSize = spToBPRounded(*pg.NormalSizeSP)
	}
}

func applyColumnAndSideFlags(setup *PageSetup, pg *paperdoc.PageGeometry) {
	if pg.Beamer != nil && *pg.Beamer {
		setup.Columns = 1
		setup.Gutter = 0
		setup.HalfColumn = false
		setup.TwoSided = false
		return
	}
	if pg.TwoSide != nil {
		setup.TwoSided = *pg.TwoSide
	}
	if pg.TwoColumn == nil || !*pg.TwoColumn {
		return
	}
	setup.Columns = 2
	setup.HalfColumn = false
	if pg.ColumnSepSP != nil && *pg.ColumnSepSP > 0 {
		setup.Gutter = spToBPRounded(*pg.ColumnSepSP)
	}
}

func applyTeXDimensions(setup *PageSetup, pg *paperdoc.PageGeometry) {
	if pg.PaperWidthSP != nil && *pg.PaperWidthSP > 0 && pg.PaperHeightSP != nil && *pg.PaperHeightSP > 0 {
		setup.Width = spToBPRounded(*pg.PaperWidthSP)
		setup.Height = spToBPRounded(*pg.PaperHeightSP)
		setup.Derived = true
	}
	if setup.Width > 0 && pg.OddSideMarginSP != nil && pg.TextWidthSP != nil && *pg.TextWidthSP > 0 {
		left := oneInchBP + spOptBP(pg.HOffsetSP) + geometry.SPToBP(float64(*pg.OddSideMarginSP))
		right := setup.Width - left - geometry.SPToBP(float64(*pg.TextWidthSP))
		if left >= 12 && right >= 12 && left+right < setup.Width*0.75 {
			setup.Left, setup.Right = text.RubyRound(left), text.RubyRound(right)
			setup.Derived = true
		}
	}
	if setup.Height > 0 && pg.TopMarginSP != nil && pg.TextHeightSP != nil && *pg.TextHeightSP > 0 {
		top := oneInchBP + spOptBP(pg.VOffsetSP) + geometry.SPToBP(float64(*pg.TopMarginSP)) +
			spOptBP(pg.HeadHeightSP) + spOptBP(pg.HeadSepSP)
		bottom := setup.Height - top - geometry.SPToBP(float64(*pg.TextHeightSP))
		if top >= 12 && bottom >= 12 && top+bottom < setup.Height*0.75 {
			setup.Top, setup.Bottom = text.RubyRound(top), text.RubyRound(bottom)
			setup.Derived = true
		}
	}
	if pg.ParIndentSP != nil && *pg.ParIndentSP >= 0 {
		setup.Indent = spToBPRounded(*pg.ParIndentSP)
	}
}
