package pageverify

import (
	"slices"
	"testing"
)

// 1/⟨σ⟩ before a fraction whose numerator is wider than its denominator: the page's numerator is a little narrower, and its denominator begins nearer.
func TestADenominatorUnderAWiderPart(t *testing.T) {
	line := []Line{{Left: 1, Top: -1.07, Right: 3.1, Bottom: -1.03}}
	of := func(top, low float64, lines []Line) []string {
		pairs := []pair{{boxAt("⟩", 0, 0), boxAt("⟩", 0, 0)}, {boxAt("z", 1, 1.7), boxAt("z", 1, low)}}
		for index := range 4 {
			left := 1 + 0.5*float64(index)
			above := [2]*Sign{boxAt("d", index+2, left), boxAt("d", index+2, top+0.4*float64(index))}
			for side := range above {
				above[side].Line, above[side].Top, above[side].Bottom = above[side].Line-1.4, above[side].Top-1.4, above[side].Bottom-1.4
			}
			pairs = append(pairs, above)
		}
		return faultKinds(gapFindings(pairs, setting{display: true, lines: lines}))
	}
	if got := of(1, 1.25, line); got != nil {
		t.Errorf("a fraction in its place: %v", got)
	}
	for _, moved := range [][2]float64{{0.6, 1.25}, {1, 0.7}} {
		if got := of(moved[0], moved[1], line); !slices.Equal(got, []string{"gap"}) {
			t.Errorf("moved to %v: %v", moved, got)
		}
	}
	if got := of(1, 1.25, nil); !slices.Equal(got, []string{"gap"}) {
		t.Errorf("another row above it: %v", got)
	}
}

// Two numerators with a plus between them that TeX squeezed.
func TestAPlusBetweenFractions(t *testing.T) {
	of := func(state squeeze, second float64) []string {
		pairs := []pair{{boxAt("F", 0, 0), boxAt("F", 0, 0)}, {boxAt("G", 1, 1.4), boxAt("G", 1, second)}, {boxAt("+", 2, 0.7), boxAt("+", 2, 0.9)}}
		for side := range pairs[2] {
			own := pairs[2][side]
			own.Line, own.Top, own.Bottom, own.Squeezed = own.Line+0.7, own.Top+0.7, own.Bottom+0.7, state
		}
		return faultKinds(gapFindings(pairs, setting{display: true}))
	}
	if got := of(wholeWidth, 1.9); got != nil {
		t.Errorf("a squeezed line: %v", got)
	}
	if one, other := of(0, 1.9), of(wholeWidth, 2.3); one == nil || other == nil {
		t.Errorf("no squeezed line %v, too much room %v", one, other)
	}
}
