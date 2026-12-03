package inkdiff

import (
	"image"
	"image/color"
	"sync"
	"testing"
)

// raceInk is a 24 by 18 white rendering with each rectangle (left, top, right, bottom) black.
func raceInk(rectangles ...[4]int) Ink {
	picture := image.NewGray(image.Rect(0, 0, 24, 18))
	for row := range 18 {
		for col := range 24 {
			dark := false
			for _, rectangle := range rectangles {
				dark = dark || col >= rectangle[0] && col < rectangle[2] && row >= rectangle[1] && row < rectangle[3]
			}
			value := uint8(255)
			if dark {
				value = 0
			}
			picture.SetGray(col, row, color.Gray{Y: value})
		}
	}
	return FromImage(picture)
}

// TestConcurrentInkComparisons shares immutable ink values between workers: a comparison and a
// crop both read their pixels and allocate their own result.
func TestConcurrentInkComparisons(t *testing.T) {
	base := raceInk([4]int{4, 4, 10, 9})
	moved := raceInk([4]int{5, 5, 11, 10})
	far := raceInk([4]int{18, 10, 22, 15})
	if len(Changed(base, moved)) != 0 {
		t.Fatalf("a one-pixel move changed %v", Changed(base, moved))
	}
	if len(Changed(base, far)) != 2 {
		t.Fatalf("a far move changed %v, want two regions", Changed(base, far))
	}
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 20 {
				if changed := Changed(base, moved); len(changed) != 0 {
					t.Errorf("moved ink changed %v", changed)
					return
				}
				if changed := Changed(base, far); len(changed) != 2 {
					t.Errorf("far ink changed %v, want two regions", changed)
					return
				}
				if base.Count() != 30 {
					t.Errorf("base has %d dark pixels, want 30", base.Count())
					return
				}
				cropped := base.Crop(12, 9)
				if cropped.Width != 12 || cropped.Height != 9 || cropped.Count() != 30 {
					t.Errorf("crop = %d by %d, %d dark", cropped.Width, cropped.Height, cropped.Count())
					return
				}
			}
		})
	}
	wait.Wait()
}

// TestInkEdgeInputs: empty renderings have no ink, a crop of nothing is empty, and a size
// mismatch is reported as one box covering the larger of the two.
func TestInkEdgeInputs(t *testing.T) {
	empty := FromImage(image.NewGray(image.Rect(0, 0, 0, 0)))
	if empty.Width != 0 || empty.Height != 0 || empty.Count() != 0 {
		t.Errorf("empty ink = %+v", empty)
	}
	if changed := Changed(empty, empty); len(changed) != 0 {
		t.Errorf("empty comparison changed %v", changed)
	}
	if cropped := empty.Crop(0, 0); cropped.Width != 0 || cropped.Height != 0 || cropped.Count() != 0 {
		t.Errorf("crop of empty = %+v", cropped)
	}
	var zero Ink
	if zero.Count() != 0 {
		t.Errorf("zero value has %d dark pixels", zero.Count())
	}
	small := FromImage(image.NewGray(image.Rect(2, 3, 5, 5)))
	other := FromImage(image.NewGray(image.Rect(0, 0, 4, 6)))
	if small.Width != 3 || small.Height != 2 {
		t.Errorf("offset bounds gave %d by %d", small.Width, small.Height)
	}
	changed := Changed(small, other)
	if len(changed) != 1 || changed[0] != (Box{0, 0, 3, 5}) {
		t.Errorf("size mismatch = %v, want one box 0,0,3,5", changed)
	}
}
