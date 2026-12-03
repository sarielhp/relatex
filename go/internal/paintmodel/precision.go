package paintmodel

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
)

// The text emission model of PDFTextPrecision: LuaTeX's horizontal TJ adjustments use a
// coarser raster than TeX sp. This models text emission only. Vertical positions and
// advances retain their existing bounds, rules have RuleToleranceBP; transformed, clipped
// or nonblack paint is still rejected.
const (
	PositionModel        = "luatex-horizontal-tj-1"
	coordinateTolerance  = 0.005
	RuleToleranceBP      = 0.01
	advanceToleranceBP   = 0.02
	RichToleranceBP      = 0.005
	RichAdvanceTolerance = 0.02
)

var paintID = regexp.MustCompile(`\A[gr]\d+\z`)

// NativeGlyphInput is one native table glyph before projection to bp.
type NativeGlyphInput struct {
	Text string

	Font        string
	InvalidFont bool
	missingFont bool

	HasSlot     bool
	Slot        int64
	InvalidSlot bool
	BaselineSP  [2]float64
	WidthSP     float64
	SizeSP      float64

	Color    string
	HasColor bool
	Cell     int64
	HasCell  bool
}

// ExpectedGlyph is a native table glyph projected to bp and its resolved PDF font and Unicode text.
type ExpectedGlyph struct {
	Text     string
	Baseline [2]float64
	Width    float64
	Size     float64
	Font     string
}

// ObservedGlyph is one glyph atom read from a PDF paint trace.
type ObservedGlyph struct {
	ID       string
	Text     string
	Baseline [2]float64
	Width    float64
	Size     float64
	Font     string
	Safe     bool
}

// ProjectGlyph resolves native slots to Unicode and projects the glyph into PDF coordinates.
func ProjectGlyph(glyph NativeGlyphInput, fonts FontProof) (ExpectedGlyph, error) {
	text := glyph.Text
	name := FontName(glyph.Font)
	if glyph.HasSlot {
		if glyph.InvalidSlot || glyph.Slot < 0 || glyph.Slot > 255 {
			return ExpectedGlyph{}, refusal("Invalid native eight-bit font slot")
		}
		mapping, present := fonts.Encodings[name]
		if !present || mapping == nil {
			return ExpectedGlyph{}, refusal("Missing PDF font encoding: %s", name)
		}
		value, ok := mapping[strconv.FormatInt(glyph.Slot, 10)]
		if !ok {
			return ExpectedGlyph{}, refusal("Missing PDF font slot: %s:%d", name, glyph.Slot)
		}
		text = value
	}
	if text == "[unmapped]" || text == "" {
		return ExpectedGlyph{}, refusal("Unmapped native table glyph")
	}
	font := name
	if mapped, ok := fonts.Names[name]; ok {
		font = mapped
	}
	return ExpectedGlyph{
		Text:     text,
		Baseline: [2]float64{geometry.SPToBP(glyph.BaselineSP[0]), geometry.SPToBP(glyph.BaselineSP[1])},
		Width:    geometry.SPToBP(glyph.WidthSP),
		Size:     geometry.SPToBP(glyph.SizeSP),
		Font:     font,
	}, nil
}

// PrecisionIdentity reports whether an expected and observed glyph have the same text, font and size.
func PrecisionIdentity(expected ExpectedGlyph, observed ObservedGlyph) bool {
	return expected.Text == observed.Text && expected.Font == observed.Font &&
		math.Abs(expected.Size-observed.Size) <= coordinateTolerance
}

func precisionErrorsPair(expectedBase [2]float64, expectedSize float64, observedBase, origin [2]float64) (raw, residual []float64) {
	target := [2]float64{expectedBase[0] + origin[0], expectedBase[1] + origin[1]}
	raw = []float64{math.Abs(target[0] - observedBase[0]), math.Abs(target[1] - observedBase[1])}
	quantum := expectedSize / 1000.0
	return raw, []float64{math.Max(raw[0]-quantum, 0.0), raw[1]}
}

// PrecisionErrors returns the raw baseline error and the residual after the TJ raster allowance.
func PrecisionErrors(expected ExpectedGlyph, observed ObservedGlyph, origin [2]float64) (raw, residual []float64) {
	return precisionErrorsPair(expected.Baseline, expected.Size, observed.Baseline, origin)
}

// PrecisionMatch reports whether expected and observed match within advance and baseline tolerances.
func PrecisionMatch(expected ExpectedGlyph, observed ObservedGlyph, origin [2]float64) bool {
	if !PrecisionIdentity(expected, observed) || math.Abs(expected.Width-observed.Width) > advanceToleranceBP {
		return false
	}
	_, residual := PrecisionErrors(expected, observed, origin)
	return residual[0] <= coordinateTolerance && residual[1] <= coordinateTolerance
}

// NativeRect converts a native rule's [x, y, width, height] in sp to [x0, y0, x1, y1] in bp.
func NativeRect(rectSP [4]float64) [4]float64 {
	x, y := geometry.SPToBP(rectSP[0]), geometry.SPToBP(rectSP[1])
	width, height := geometry.SPToBP(rectSP[2]), geometry.SPToBP(rectSP[3])
	return [4]float64{x, y, x + width, y + height}
}

// Maximum is values.max || 0.0.
func Maximum(values []float64) float64 {
	if len(values) == 0 {
		return 0.0
	}
	result := values[0]
	for _, value := range values[1:] {
		if value > result {
			result = value
		}
	}
	return result
}

func checkRuleMatch(target, rect []float64, safe bool) ([]float64, error) {
	errs := make([]float64, 4)
	within := safe
	for axis := range 4 {
		errs[axis] = math.Abs(target[axis] - rect[axis])
		within = within && errs[axis] <= RuleToleranceBP
	}
	if !within {
		return nil, refusal("Native/PDF table rule binding differs")
	}
	return errs, nil
}

func validateBindingIDs(ids []string, prefix string) error {
	seen := make([]string, 0, len(ids))
	for _, id := range ids {
		if slices.Contains(seen, id) {
			return refusal("Duplicate or malformed table paint binding")
		}
		if !paintID.MatchString(id) || !strings.HasPrefix(id, prefix) {
			return refusal("Duplicate or malformed table paint binding")
		}
		seen = append(seen, id)
	}
	return nil
}

// Translated is rect [x0, y0, x1, y1] moved by origin.
func Translated(rect []float64, origin [2]float64) []float64 {
	result := make([]float64, len(rect))
	for index, value := range rect {
		result[index] = value + origin[index%2]
	}
	return result
}
