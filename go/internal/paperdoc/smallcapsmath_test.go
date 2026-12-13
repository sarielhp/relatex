package paperdoc

import "testing"

// A math span carries no style (and no copied formula text): the small-caps marking of a
// formula's \text lives in its MathML (the mtext's smallcaps class), so a styled math span
// is refused like any other non-text span's style.
func TestValidateSpanStyleOnMathSpanRefused(t *testing.T) {
	style := &Style{
		Source: new("nfss-font-id"), FontID: new(int64(70)), FontName: new("ptmrc8t"),
		SizeSP: new(int64(484966)), Encoding: new("T1"), Family: new("ptm"),
		Series: new("m"), Shape: new("sc"), Generic: new("serif"),
	}
	v := &validation{doc: &Document{Labels: map[string]*Label{}}, nodes: map[string]*Node{"m1": {ID: "m1", Type: "math"}}}
	expectPaperFailure(t, "Style on non-text content", func() {
		v.validateSpan(&Span{Type: "math", Node: new("m1"), Style: style})
	})
}
