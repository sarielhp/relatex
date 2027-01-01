package pageverify

import "testing"

// The || and the \hline\hline of an array: two lines in print are two on the page, and one is one too few.
func TestADoubleLineIsTwo(t *testing.T) {
	signs := []at{{text: "a", left: 0, line: 1}, {text: "b", left: 1.5, line: 1}, {text: "c", left: 0, line: 2.4}, {text: "d", left: 1.5, line: 2.4}}
	for name, own := range map[string]struct{ one, other Line }{
		"upright": {Line{Left: 0.9, Top: 0.2, Right: 0.94, Bottom: 2.6}, Line{Left: 1.14, Top: 0.2, Right: 1.18, Bottom: 2.6}},
		"across":  {Line{Left: -0.2, Top: 1.2, Right: 2.2, Bottom: 1.24}, Line{Left: -0.2, Top: 1.44, Right: 2.2, Bottom: 1.48}},
	} {
		inPrint := printed(signs...)
		for _, l := range []Line{own.one, own.other} {
			inPrint.Lines = append(inPrint.Lines, Line{Left: 10 * l.Left, Top: 10 * l.Top, Right: 10 * l.Right, Bottom: 10 * l.Bottom, Row: 3})
		}
		page := drawn(signs...)
		onPage := func(l Line) DrawnLine {
			return DrawnLine{Kind: "border", Left: 20 * l.Left, Top: 20 * l.Top, Right: 20 * l.Right, Bottom: 20 * l.Bottom}
		}
		page.Lines = []DrawnLine{onPage(own.one), onPage(own.other)}
		t.Run(name, func(t *testing.T) { silent(t, compared(inPrint, page)) })
		page.Lines = page.Lines[:1]
		t.Run(name+" but one", func(t *testing.T) { expect(t, compared(inPrint, page), "line", "is a line of its own in print") })
	}
}
