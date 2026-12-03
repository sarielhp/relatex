package figdesc

import "testing"

// TestFigureNamesItsFloat: a figure records the figure float it sits in, so a caption's block finds its pictures exactly.
func TestFigureNamesItsFloat(t *testing.T) {
	figure := Figures("../../..", citationDocument())[0]
	if len(figure.Floats) != 1 || figure.Floats[0] != "f1" {
		t.Errorf("Floats = %v, want [f1]", figure.Floats)
	}
}
