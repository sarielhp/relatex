package wcag

import (
	"math"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		hex   string
		want  RGB
		valid bool
	}{
		{"#000000", RGB{0, 0, 0}, true},
		{"#ffffff", RGB{1, 1, 1}, true},
		{"#ff0000", RGB{1, 0, 0}, true},
		{"#800000", RGB{128.0 / 255, 0, 0}, true},
		{"", RGB{}, false},
		{"fff", RGB{}, false},
		{"red", RGB{}, false},
		{"#gggggg", RGB{}, false},
		{"#12345", RGB{}, false},
		{"#ff00gg", RGB{}, false},
	}
	for _, c := range cases {
		got, ok := Parse(c.hex)
		if ok != c.valid {
			t.Errorf("Parse(%q) ok = %v, want %v", c.hex, ok, c.valid)
		}
		if c.valid && got != c.want {
			t.Errorf("Parse(%q) = %v, want %v", c.hex, got, c.want)
		}
	}
}

func TestLinear(t *testing.T) {
	if got := Linear(0); got != 0 {
		t.Errorf("Linear(0) = %v, want 0", got)
	}
	if got := Linear(0.04045); math.Abs(got-0.04045/12.92) > 1e-12 {
		t.Errorf("Linear(0.04045) = %v, want %v", got, 0.04045/12.92)
	}
	if got := Linear(1); math.Abs(got-1) > 1e-12 {
		t.Errorf("Linear(1) = %v, want 1", got)
	}
	if got, want := Linear(0.5), math.Pow((0.5+0.055)/1.055, 2.4); math.Abs(got-want) > 1e-12 {
		t.Errorf("Linear(0.5) = %v, want %v", got, want)
	}
}

func TestLuminance(t *testing.T) {
	if got := (RGB{0, 0, 0}).Luminance(); got != 0 {
		t.Errorf("black luminance = %v, want 0", got)
	}
	if got := (RGB{1, 1, 1}).Luminance(); math.Abs(got-1) > 1e-12 {
		t.Errorf("white luminance = %v, want 1", got)
	}
	if got, want := (RGB{1, 0, 0}).Luminance(), 0.2126; math.Abs(got-want) > 1e-12 {
		t.Errorf("red luminance = %v, want %v", got, want)
	}
}

func TestRatio(t *testing.T) {
	black, white := RGB{0, 0, 0}, RGB{1, 1, 1}
	if got := Ratio(black, white); math.Abs(got-21) > 1e-9 {
		t.Errorf("Ratio(black, white) = %v, want 21", got)
	}
	if got := Ratio(white, black); math.Abs(got-21) > 1e-9 {
		t.Errorf("Ratio(white, black) = %v, want 21", got)
	}
	if got := Ratio(black, black); got != 1 {
		t.Errorf("Ratio(black, black) = %v, want 1", got)
	}
	if Ratio(black, white) < TextRatio {
		t.Errorf("black on white must meet TextRatio")
	}
}
