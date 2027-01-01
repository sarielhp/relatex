package pagetext

import "testing"

func TestALinkInsideAnotherToTheSamePlaceIsOne(t *testing.T) {
	outer := annotation{rect: [4]float64{100, 500, 160, 510}, dest: "problem.4"}
	inner := annotation{rect: [4]float64{152, 499, 160, 510}, dest: "problem.4"}
	elsewhere := annotation{rect: [4]float64{152, 499, 160, 510}, dest: "problem.5"}
	beside := annotation{rect: [4]float64{170, 500, 180, 510}, dest: "problem.4"}
	for name, test := range map[string]struct {
		all  []annotation
		want int
	}{
		"nested": {[]annotation{outer, inner}, 1}, "inner first": {[]annotation{inner, outer}, 1}, "twice": {[]annotation{inner, inner}, 1},
		"another place": {[]annotation{outer, elsewhere}, 2}, "side by side": {[]annotation{outer, beside}, 2},
	} {
		if got := outermost(test.all); len(got) != test.want {
			t.Errorf("%s: %d links, want %d", name, len(got), test.want)
		}
	}
}
