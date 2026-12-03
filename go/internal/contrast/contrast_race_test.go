package contrast

import (
	"math"
	"sync"
	"testing"
)

// TestParseRefusesMalformedColours: only #rrggbb is a colour; CSS forms, short forms and out of
// range digits are refused, never guessed.
func TestParseRefusesMalformedColours(t *testing.T) {
	for _, hex := range []string{"#000000", "#FFFFFF", "#0a1B2c"} {
		if _, ok := Parse(hex); !ok {
			t.Errorf("Parse(%q) refused a hex colour", hex)
		}
	}
	for _, hex := range []string{"", "#fff", "#12345", "#1234567", "000000", " #000000", "red", "rgb(0, 0, 0)",
		"#gggggg", "#00 000", "#-10000"} {
		if color, ok := Parse(hex); ok {
			t.Errorf("Parse(%q) = %v, want a refusal", hex, color)
		}
	}
}

// TestWorstAndAdjustEdges: no backgrounds has no worst ratio (and leaves the ink alone), and the
// extreme luminances still give the WCAG extreme ratio.
func TestWorstAndAdjustEdges(t *testing.T) {
	black, white := RGB{0, 0, 0}, RGB{1, 1, 1}
	if ratio := Ratio(black, white); math.Abs(ratio-21) > 1e-9 {
		t.Errorf("black on white reads %.12f, want 21", ratio)
	}
	if ratio := Ratio(white, white); ratio != 1 {
		t.Errorf("white on white reads %v, want 1", ratio)
	}
	if worst := Worst(black, nil); !math.IsInf(worst, 1) {
		t.Errorf("Worst without backgrounds is %v, want +Inf", worst)
	}
	if got := Adjust(white, nil, TextRatio, false); got != white {
		t.Errorf("Adjust without backgrounds changed %v to %v", white, got)
	}
}

// TestConcurrentContrastAndAdjust: the arithmetic and the adjustment search share no mutable
// state, so many readers get the same answers.
func TestConcurrentContrastAndAdjust(t *testing.T) {
	inks := []RGB{{0, 1, 0}, {1, 0, 0}, {0, 0, 1}, {0, 0, 0}, {1, 1, 1}}
	background := RGB{float64(0xfa) / 255, float64(0xf9) / 255, float64(0xf6) / 255}
	want := Adjust(inks[0], []RGB{background}, TextRatio, false)

	errs := make(chan error, 8)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 25 {
				if got := Adjust(inks[0], []RGB{background}, TextRatio, false); got != want {
					errs <- errContrast("adjust changed")
					return
				}
				for _, ink := range inks {
					if ratio := Ratio(ink, background); math.IsNaN(ratio) || ratio < 1 {
						errs <- errContrast("ratio out of range")
						return
					}
				}
				taken := map[string]bool{want.Hex(): true}
				moved := Distinct(want, inks[0], false, func(hex string) bool { return taken[hex] })
				if moved.Hex() == want.Hex() {
					errs <- errContrast("distinct did not move")
					return
				}
			}
		})
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if ratio := Worst(want, []RGB{background}); ratio < TextRatio {
		t.Errorf("adjusted %s reads at %.2f, below %.1f", want.Hex(), ratio, TextRatio)
	}
}

type errContrast string

func (e errContrast) Error() string { return string(e) }
