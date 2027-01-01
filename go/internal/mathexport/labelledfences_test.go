package mathexport

import "testing"

// Heard before: "k, cap x evaluated at cap b minus the same expression evaluated at mu", "vertical line, dot evaluated at cap k".
func TestLabelledFencesAreNoValues(t *testing.T) {
	const (
		bar, dot, gap = "<mo>|</mo>", "<mo>⋅</mo>", `<mspace width="4pt"/>`
		ring          = "<mi>𝑘</mi><mo stretchy=\"false\">[</mo><mi>𝑋</mi>"
		half          = "<mfrac><mi>m</mi><mn>2</mn></mfrac>"
		line          = "_vertical,_line,"
		double        = "_double,_vertical,_line,"
		ended         = "_sub,$low,_super,$high,_end,_super)"
	)
	scripts := func(sign, raised string) string {
		return `<msubsup><mpadded height="0.5em"><mo stretchy="false">` + sign + `</mo></mpadded><mi>𝐾</mi>` + raised + `</msubsup>`
	}
	low := `<msub><mpadded height="0.5em"><mo>|</mo></mpadded><mi>𝐾</mi></msub>`
	for body, want := range map[string]string{
		ring + scripts("]", testIndex):                            "_(_open,_bracket,$body,_close,_bracket,_sub,$low,_super,_open,_paren,$high,_close,_paren,_end,_super)",
		ring + scripts("]", "<mi>∨</mi>"):                         "_(_open,_bracket,$body,_close,_bracket," + ended,
		ring + scripts("]", "<mn>1</mn>"):                         "",
		ring + scripts("]", "<mo>∞</mo>"):                         "",
		"<mi>𝑢</mi>" + scripts("|", "<mi>∗</mi>"):                 "_(" + line + ended,
		"<mi>𝑢</mi>" + scripts("|", "<mi>int</mi>"):               "_(" + line + ended,
		"<mi>𝑢</mi>" + scripts("|", "<mi>𝑏</mi>"):                 "",
		"<mi>𝑢</mi>" + low:                                        "",
		bar + dot + low:                                           "_(" + line + "_dot," + line + "_sub,$low)",
		bar + gap + low:                                           "_(" + line + line + "_sub,$low)",
		bar + "<mi>𝑥</mi>" + low:                                  "",
		"<mi>𝑡</mi>" + bar + bar + gap + bar + scripts("|", half): "_(" + double + double + "_sub,$low,_raised,_to,$high,_power)",
		bar + bar + dot + bar + low:                               "_(" + double + "_dot," + double + "_sub,$low)",
	} {
		if got := namesIn(body); got != want {
			t.Errorf("%s:\n got %q\nwant %q", body, got, want)
		}
	}
}
