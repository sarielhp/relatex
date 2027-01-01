package browser

import (
	"math"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/inline"
)

// tableScale is the size the page must show table lengths at (decision 076, amended 2026-12-21):
// the document's body size is the root text size, for a table's lengths as for its text.
type tableScale struct{ base, root float64 }

// readTableScale reads the root text size beside an observed element.
func readTableScale(base int64, rem field) tableScale {
	return tableScale{float64(base), number(rem.required())}
}

func (s tableScale) pixels(sp any) float64 { return number(sp) * s.root / s.base }

// measure compares an element's size in px with a grid length in sp.
func (s tableScale) measure(observed field, sp any) { measurePixels(observed, s.pixels(sp)) }

func measurePixels(observed field, expected float64) {
	if math.Abs(number(observed.required())-roundFloat(expected, 6)) >= tolerance {
		fail("Browser changed table %s", observed.name)
	}
}

// ruleBand is the near edge and the thickness in px of a rule whose center line is at centerSP: a
// line keeps its TeX thickness, a bar scales.
func (s tableScale) ruleBand(centerSP float64, thicknessSP any, style string) (edge, thickness float64) {
	thickness = s.pixels(thicknessSP)
	if htmlkit.RuleKeepsThickness(thicknessSP, style) {
		thickness = pixels(thicknessSP)
	}
	return s.pixels(centerSP) - float64(thickness/2), thickness
}

// richRuleBand is ruleBand for a rich table's rule: a line along the edge it is placed from stays
// there at any size.
func (s tableScale) richRuleBand(centerSP float64, thicknessSP any, style string) (edge, thickness float64) {
	edge, thickness = s.ruleBand(centerSP, thicknessSP, style)
	if htmlkit.RuleKeepsThickness(thicknessSP, style) && htmlkit.RuleTouches(centerSP, thicknessSP) {
		edge = min(0, math.Copysign(thickness, centerSP))
	}
	return edge, thickness
}

// shownSpan is a span as the page shows it, and whether a table cell holds it.
type shownSpan struct {
	inline.Shown
	inCell bool
}

func shownSpans(root string, content []any) []shownSpan {
	result := []shownSpan{}
	for _, value := range content {
		inCell := asMap(value)["type"] == "table_grid"
		for _, shown := range inline.FlatShown(root, []any{value}) {
			result = append(result, shownSpan{shown, inCell})
		}
	}
	return result
}
