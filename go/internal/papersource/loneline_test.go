package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/reading"
)

func TestALineBetweenTwoFills(t *testing.T) {
	columns := []reading.Extent{{Left: 50, Right: 290}, {Left: 310, Right: 550}}
	line := func(left, right float64, skip int, boxes ...[4]float64) []flushLine {
		return []flushLine{{left: left, right: right, top: 100, bottom: 110, skip: skip, obstacles: boxes}}
	}
	for name, test := range map[string]struct {
		lines []flushLine
		want  bool
	}{
		"over both columns":    {line(274, 326, reading.SkipPlain), true},
		"in the first":         {line(144, 196, reading.SkipPlain), true},
		"off the middle":       {line(276, 328, reading.SkipPlain), false},
		"indented a little":    {line(70, 270, reading.SkipPlain), false},
		"beside a picture":     {line(144, 196, reading.SkipPlain, [4]float64{60, 90, 90, 130}), false},
		"of a box, no skips":   {line(144, 196, reading.SkipUnknown), false},
		"the first of several": {append(line(144, 196, reading.SkipPlain), line(50, 290, reading.SkipPlain)...), false},
	} {
		if got := aloneInMiddle(test.lines, columns); got != test.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestTheLastLineOfABoxInACentredLine(t *testing.T) {
	abstract := []reading.Extent{{Left: 65, Right: 535}, {Left: 65, Right: 535}, {Left: 65, Right: 300}}
	for name, test := range map[string]struct {
		line reading.Extent
		want int
	}{
		"at the edge of the abstract": {reading.Extent{Left: 65, Right: 400}, reading.SkipPlain},
		"in the middle under it":      {reading.Extent{Left: 200, Right: 400}, reading.SkipCentre},
		"as wide as the abstract":     {reading.Extent{Left: 65, Right: 535}, reading.SkipCentre},
	} {
		reader := &lineReader{order: []string{"abstract", "terms"}, nested: map[string]bool{"terms": true},
			lines: map[string][]reading.Extent{"abstract": abstract, "terms": {test.line}}, skips: map[string][]int{"terms": {reading.SkipCentre}}}
		if got := reader.ownSkips(1); !slices.Equal(got, []int{test.want}) {
			t.Errorf("%s: %v", name, got)
		}
	}
}
