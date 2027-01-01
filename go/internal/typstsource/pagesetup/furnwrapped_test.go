package pagesetup

import (
	"slices"
	"strings"
	"testing"
)

func TestRowOfTwoLines(t *testing.T) {
	notice := "Under consideration for a journal and set by its class on two lines"
	line := func(y float64, text string) []furnSpecWord { return furnWords(y, 54, strings.Fields(text)...) }
	page := func(first, second string) LayoutPage {
		return furnPageOf(append(furnBodyLines(100, 40), line(40, first), line(52, second)))
	}
	cases := []struct {
		name, first, second string
		head                int
	}{
		{"the folio ends the first line", "Under consideration for a journal and 1", "set by its class on two lines", 2},
		{"the second line goes on", "Under consideration for a journal and 1", "set by its class on two lines and more", 0},
		{"a short beginning", "Under", "consideration for a journal and set by its class on two lines", 0},
	}
	for _, c := range cases {
		if got := furnStyledEdges(page(c.first, c.second), []string{notice, "1"}, nil).head; got != c.head {
			t.Errorf("%s: %d head lines, want %d", c.name, got, c.head)
		}
	}
	if got := furnCutRow("ab cd ef", 4); !slices.Equal(got, []string{"ab cd", " ef"}) {
		t.Errorf("furnCutRow = %q", got)
	}
}

// A head wider than its block is set smaller where it does not fit in Typst's font either.
func TestHeadWiderThanItsBlock(t *testing.T) {
	block := furnPlace{left: 100, right: 300}
	line := furnLine{size: 10, segments: []furnSegment{{x0: 100, x1: 280}, {x0: 285, x1: 325}}}
	if got := block.fitted(line, "[x]"); !strings.Contains(got, "let line = [x]; set text(size: ") {
		t.Errorf("fitted = %s, want the line measured", got)
	}
	line.segments = line.segments[:1]
	if got := block.fitted(line, "[x]"); got != "[x]" {
		t.Errorf("fitted = %s, want the line as it is", got)
	}
}

// The lines of a head that stands lower than the margin allows keep on the paper; the widest distance gives way.
func TestHeadRoom(t *testing.T) {
	bases := func(top float64) []float64 {
		out := []float64{}
		for _, line := range (furnPlace{top: top}).headRoom("head", []furnLine{{base: 30}, {base: 40}, {base: 82}}) {
			out = append(out, line.base)
		}
		return out
	}
	if got := bases(60); !slices.Equal(got, []float64{30, 40, 58}) {
		t.Errorf("bases = %v, want the last line 28pt below the first", got)
	}
	if got := bases(100); !slices.Equal(got, []float64{30, 40, 82}) {
		t.Errorf("bases = %v, want them as recorded", got)
	}
}
