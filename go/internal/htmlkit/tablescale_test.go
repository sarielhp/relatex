package htmlkit

import (
	"regexp"
	"strconv"
	"testing"
)

const twelvePoints = 786_432

// Lengths are in rem of the body size: 10 pt columns grow by the factor of 10 pt text, and the
// digits are complete, so a browser's truncation to layout units loses none.
func TestTableScaleWritesRem(t *testing.T) {
	for _, test := range []struct {
		name     string
		base, sp int64
		want     string
	}{
		{"body size", 655_360, 655_360, "1rem"},
		{"10 pt paper", 655_360, 5_666_171, "8.6455078125rem"},
		{"12 pt paper", twelvePoints, 6_642_121, "8.4462890625rem"},
		{"no body size", 0, 655_360, "1rem"},
		{"negative", 655_360, -65_536, "-0.099609375rem"},
		{"nothing", 655_360, 0, "0rem"},
	} {
		if got := NewTableScale(test.base).Length(test.sp); got != test.want {
			t.Errorf("%s: %s, want %s", test.name, got, test.want)
		}
	}
}

// Distances come from the coordinates of their ends, so a row of them adds up to the whole.
func TestTableScaleDistancesAddUp(t *testing.T) {
	scale := NewTableScale(655_360)
	const part = 100_123
	total := 0.0
	for index := range int64(7) {
		total += scale.Coordinate((index+1)*part) - scale.Coordinate(index*part)
	}
	if want := scale.Coordinate(int64(7 * part)); total != want {
		t.Errorf("parts add up to %v, want %v", total, want)
	}
}

// A line keeps its TeX thickness about its scaled center; a bar thicker than 2 pt scales whole.
func TestRuleBandKeepsHairlines(t *testing.T) {
	scale := NewTableScale(655_360)
	const line = "0.5px"
	thickness := int64(24_668) // half a CSS pixel
	for _, test := range []struct {
		name              string
		center, thickness int64
		style, edge, size string
	}{
		{"line on its edge", 0, thickness, "", "-0.25px", line},
		{"line off its edge", 655_360, thickness, "", "calc(1rem + -0.25px)", line},
		{"line along its edge, outside", -thickness / 2, thickness, "", "-0.5px", line},
		{"line along its edge, inside", thickness / 2, thickness, "", "0px", line},
		{"bar", 655_360, 655_360, "", "0.5rem", "1rem"},
		{"double rule wider than a bar", 0, 8 * thickness, "double", "-2px", "4px"},
	} {
		edge, size := scale.RuleBand(test.center, test.thickness, test.style)
		if !near(edge, test.edge) || !near(size, test.size) {
			t.Errorf("%s: %s, %s, want %s, %s", test.name, edge, size, test.edge, test.size)
		}
	}
	edge, size := scale.SnappedRuleBand(655_360, 327_680, thickness)
	if edge != "calc(0.5rem + -0.25px)" || size != "0.5px" {
		t.Errorf("snapped line: %s, %s", edge, size)
	}
	if edge, size = scale.SnappedRuleBand(655_360, 327_680, 655_360); edge != "0rem" || size != "1rem" {
		t.Errorf("snapped bar: %s, %s", edge, size)
	}
}

// The gap of a rule scales with the text and the rule in it does not: a length between a grid line
// and a rule's edge holds both parts, and a pixel scale has the one unit.
func TestLengthsBetweenEdges(t *testing.T) {
	const line = 24_668 // half a CSS pixel
	scale, pixel := NewTableScale(655_360), PixelTableScale()
	for _, test := range []struct{ name, got, want string }{
		{"grid lines", scale.Between(scale.Edge(0), scale.Edge(655_360)), "1rem"},
		{"no length", scale.Between(scale.Edge(0), scale.Edge(0)), "0rem"},
		{"to a line's far edge", scale.Between(scale.Edge(0), scale.RuleEdge(655_360, line, 1)), "calc(1rem + 0.25px)"},
		{"across a line", scale.Between(scale.RuleEdge(655_360, line, -1), scale.RuleEdge(655_360, line, 1)), "0.5px"},
		{"to a bar's far edge", scale.Between(scale.Edge(0), scale.RuleEdge(655_360, 655_360, 1)), "1.5rem"},
		{"in pixels", pixel.Between(pixel.Edge(0), pixel.Edge(655_360)), "13.281250px"},
	} {
		if test.got != test.want {
			t.Errorf("%s: %s, want %s", test.name, test.got, test.want)
		}
	}
}

var cssNumber = regexp.MustCompile(`-?[0-9.]+`)

// near compares CSS lengths to a thousandth of their units.
func near(got, want string) bool {
	round := func(text string) string {
		return cssNumber.ReplaceAllStringFunc(text, func(number string) string {
			value, _ := strconv.ParseFloat(number, 64)
			return strconv.FormatFloat(value, 'f', 3, 64)
		})
	}
	return round(got) == round(want)
}
