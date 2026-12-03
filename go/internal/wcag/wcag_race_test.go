package wcag

import (
	"math"
	"slices"
	"sync"
	"testing"
)

const raceColourText = "The red line, a blue box, and red again."

var raceColourNames = []string{"red", "blue"}

func raceColours(t *testing.T) []RGB {
	t.Helper()
	hexes := []string{"#000000", "#ffffff", "#777777", "#1b1b1b", "#4a4a4a", "#767676", "#ff0000", "#00ff00", "#0000ff"}
	colours := make([]RGB, len(hexes))
	for index, hex := range hexes {
		colour, ok := Parse(hex)
		if !ok {
			t.Fatalf("Parse(%q) failed", hex)
		}
		colours[index] = colour
	}
	return colours
}

func checkRaceContrasts(t *testing.T, colours []RGB) {
	t.Helper()
	for _, colour := range colours {
		luminance := colour.Luminance()
		if luminance < 0 || luminance > 1 {
			t.Errorf("luminance of %v = %v", colour, luminance)
			continue
		}
		for _, other := range colours {
			ratio := Ratio(colour, other)
			if ratio < 1 || math.Abs(ratio-Ratio(other, colour)) > 1e-12 {
				t.Errorf("Ratio(%v, %v) = %v", colour, other, ratio)
			}
		}
	}
	if names := ColourNames(raceColourText); !slices.Equal(names, raceColourNames) {
		t.Errorf("ColourNames = %v; want %v", names, raceColourNames)
	}
}

func TestConcurrentContrastAndColourNameLookups(t *testing.T) {
	colours := raceColours(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				checkRaceContrasts(t, colours)
			}
		})
	}
	wg.Wait()
}

func TestContrastBoundaries(t *testing.T) {
	black, _ := Parse("#000000")
	white, _ := Parse("#ffffff")
	if ratio := Ratio(black, white); math.Abs(ratio-21) > 1e-9 {
		t.Errorf("black on white = %v; want 21", ratio)
	}
	if ratio := Ratio(white, white); ratio != 1 {
		t.Errorf("a colour on itself = %v; want 1", ratio)
	}
	if ratio := Ratio(black, black); ratio != 1 {
		t.Errorf("black on black = %v; want 1", ratio)
	}
	if got := Linear(0); got != 0 {
		t.Errorf("Linear(0) = %v", got)
	}
	if got := Linear(1); math.Abs(got-1) > 1e-12 {
		t.Errorf("Linear(1) = %v", got)
	}
	if low, high := Linear(0.04045), Linear(0.04046); low >= high {
		t.Errorf("Linear is not increasing at its threshold: %v, %v", low, high)
	}
	for _, bad := range []string{"", "#fff", "ffffff", "#gggggg", "#12345", "#1234567", "# 12345"} {
		if _, ok := Parse(bad); ok {
			t.Errorf("Parse(%q) accepted a malformed colour", bad)
		}
	}
	if colour, ok := Parse("#ABCDEF"); !ok || math.Abs(colour[0]-float64(0xAB)/255) > 1e-12 {
		t.Errorf("Parse(#ABCDEF) = %v, %v", colour, ok)
	}
}

func TestColourNameBoundaries(t *testing.T) {
	cases := map[string][]string{
		"":                                      {},
		"nonsense":                              {},
		"grey and orange and violet":            {"gray", "orange", "violet"},
		`\textcolor{red}{x} but the green line`: {"green"},
		"a red-black tree":                      {},
		"Green's function":                      {},
		"a Gray code":                           {},
		"the red carpet":                        {},
		"colourless":                            {},
	}
	for text, want := range cases {
		if got := ColourNames(text); !slices.Equal(got, want) {
			t.Errorf("ColourNames(%q) = %v; want %v", text, got, want)
		}
	}
}
