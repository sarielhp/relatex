package pageverify

// suite: unit

import "testing"

// The limits under a large sign are not under its accent (papers3/0853, \mathring\prod with "i∈I" under it).
func TestLimitsAreNotUnderAnAccent(t *testing.T) {
	sign := func(left, right, top, bottom, size float64) *Sign {
		return &Sign{Left: left, Right: right, Top: top, Bottom: bottom, Size: size}
	}
	ring := sign(0, 0.75, 0, 0.3, 1)
	base := []*Sign{sign(0, 0.9, 0.4, 1.8, 1), sign(0, 0.2, 2, 2.4, 0.7), sign(0.25, 0.6, 2, 2.4, 0.7)}
	if got := covered(ring, base); got != [2]int{1, 1} {
		t.Errorf("covered %v", got)
	}
	base[1], base[2] = sign(0, 0.2, 0.9, 1.4, 0.7), sign(0.25, 0.6, 0.9, 1.4, 0.7)
	if got := covered(ring, base); got[0] != 3 {
		t.Errorf("letters beside each other: %v", got)
	}
}

// The arrow of \vec has no width in an OpenType font: it is drawn left of its place (books/0004). Drawn there over a letter it is no fault,
// and a real shift of the page's arrow still is one.
func TestAnAccentWithoutWidthHasItsMiddleInItsInk(t *testing.T) {
	letter := &Sign{Char: "c", Size: 1, Left: 0, Right: 0.43}
	printed := &Sign{Char: "→", Size: 1, Left: 0.52, Right: 0.52}
	for _, test := range []struct {
		left float64
		want bool
	}{{0.02, false}, {-0.5, true}, {0.5, true}} {
		shown := &Sign{Char: "→", Size: 1, Left: test.left, Right: test.left + 0.47}
		if _, wrong := aside(printed, shown, pair{letter, letter}); wrong != test.want {
			t.Errorf("shown at %v: %v", test.left, wrong)
		}
	}
}
