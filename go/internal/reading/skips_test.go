package reading

import "testing"

// A short line geometry reads as centred (a list item, a bibliography entry's last line, an
// abstract's single line: robust, separator, 2slab) stays flush left when TeX broke it with
// neither skip stretching; a centred paragraph keeps its alignment.
func TestSkipsConfirmOrVetoTheGeometry(t *testing.T) {
	for _, test := range []struct {
		name      string
		alignment string
		skips     []int
		want      string
	}{
		{"centred title, fil skips", Centred, []int{SkipCentre, SkipCentre}, Centred},
		{"list item line, plain skips", Centred, []int{SkipPlain}, ""},
		{"bibliography entry: full line, short line", Centred, []int{SkipPlain, SkipPlain}, ""},
		{"centred in a mixed paragraph", Centred, []int{SkipCentre, SkipPlain}, ""},
		{"centred, skips unknown (a \\centerline box)", Centred, []int{SkipUnknown}, Centred},
		{"centred, no lines recorded", Centred, nil, Centred},
		{"flush right, left fil only", Right, []int{SkipRight}, Right},
		{"flush right read from a centred line", Right, []int{SkipCentre}, ""},
		{"no geometry alignment stays none", "", []int{SkipCentre}, ""},
	} {
		if got := Confirm(test.alignment, test.skips); got != test.want {
			t.Errorf("%s: Confirm(%q, %v) = %q, want %q", test.name, test.alignment, test.skips, got, test.want)
		}
	}
}
func TestTeXCentresWhateverTheRoom(t *testing.T) {
	columns := []Extent{{49, 300}, {49, 563}, {312, 563}}
	authors := []Extent{{291.29, 320.71}, {158.66, 453.34}, {257.09, 351.08}}
	for _, test := range []struct {
		name  string
		lines []Extent
		skips []int
		want  bool
	}{
		{"every line with fil skips", []Extent{{49, 563}, {60, 500}}, []int{SkipCentre, SkipCentre}, true},
		{"the authors of papers5/1513, a space after the last line", authors, []int{SkipUnknown, SkipUnknown, SkipCentre}, true},
		{"a box of lines with one left edge", []Extent{{200, 300}, {200, 412}, {200, 380}}, []int{SkipUnknown, SkipUnknown, SkipCentre}, false},
		{"a line TeX did not centre", authors, []int{SkipUnknown, SkipPlain, SkipCentre}, false},
		{"no skips", authors, []int{SkipUnknown, SkipUnknown, SkipUnknown}, false},
	} {
		if got := SetCentred(test.lines, columns, test.skips); got != test.want {
			t.Errorf("%s: %v", test.name, got)
		}
	}
}
