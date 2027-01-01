package pageverify

import "testing"

// c_{\bar r}\frac{a}{b}: the bar over the r and the line of the fraction are on one level in print and touch; the page has the bar a little higher.
func TestABarBesideTheLineOfAFraction(t *testing.T) {
	signs := []at{{text: "r", left: 0, line: 1.4, high: 0.45}, {text: "a", left: 0.6, line: 0.5}, {text: "b", left: 0.6, line: 2}}
	inPrint := printed(signs...)
	inPrint.Lines = []Line{{0, 8.2, 5, 8.6, 3}, {5.5, 8.2, 12, 8.6, 3}}
	page := drawn(signs...)
	page.Lines = []DrawnLine{{Left: 0, Top: 15, Right: 10, Bottom: 16}, {Left: 11, Top: 16.4, Right: 24, Bottom: 17.2}}
	silent(t, compared(inPrint, page))
	inPrint.Lines = inPrint.Lines[1:]
	expect(t, compared(inPrint, page), "line", "a line over «r» is on the page and not printed")
}

// Two small fractions that print sets apart and the page side by side, their lines touching.
func TestTwoFractionsThatBecomeOneLine(t *testing.T) {
	inPrint := printed(at{text: "a", left: 0, line: 0.5}, at{text: "b", left: 0, line: 2}, at{text: "c", left: 1, line: 0.5}, at{text: "d", left: 1, line: 2})
	inPrint.Lines = []Line{{0, 8, 5, 8.4, 3}, {10, 8, 15, 8.4, 3}}
	page := drawn(at{text: "a", left: 0, line: 0.5}, at{text: "b", left: 0, line: 2}, at{text: "c", left: 0.5, line: 0.5}, at{text: "d", left: 0.5, line: 2})
	page.Lines = []DrawnLine{{Left: 0, Top: 16, Right: 10, Bottom: 17}, {Left: 10, Top: 16, Right: 20, Bottom: 17}}
	expect(t, compared(inPrint, page), "line", "is a line of its own in print, on the page one with the next")
}
