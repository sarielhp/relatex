package pagetext

import "testing"

// Print knows the graphic alone of a picture with labels around it, 94 by 132 bp of 108 by 134 (books/0006).
func TestAGraphicWithLabelsIsTheWholePicture(t *testing.T) {
	drawings := Drawings{1: {{72, 100, 272, 200}}, 2: {{80, 300, 174, 432}}, 3: {{72, 100, 272, 200}}}
	shown := func(width, height float64) []ShownPicture {
		return []ShownPicture{{Width: 267, Height: 133}, {Top: 900, Width: width, Height: height}, {Top: 2000, Width: 267, Height: 133}}
	}
	for _, one := range []struct {
		what          string
		width, height float64
		findings      int
	}{{"with labels", 144, 179, 0}, {"as wide and longer", 125, 260, 0}, {"smaller than its graphic", 80, 176, 1}, {"larger both ways", 260, 220, 1}} {
		if found := pictureFindings(drawings, shown(one.width, one.height), nil); len(found) != one.findings {
			t.Errorf("%s: %v", one.what, found)
		}
	}
	// Two pictures for one graphic: which of them it is, nobody knows.
	two := append(shown(144, 179), ShownPicture{Top: 3000, Width: 144, Height: 179})
	two[2], two[3] = two[3], two[2]
	if found := pictureFindings(drawings, two, nil); len(found) != 1 {
		t.Errorf("two pictures: %v", found)
	}
}
