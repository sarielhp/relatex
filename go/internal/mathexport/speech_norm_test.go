package mathexport

import "testing"

// TestNormBars locks the norm fence pair: a matched pair is one group with its operand, while a
// lone bar, a collector fence, a scripted closing bar and a pair whose content would stretch stay
// as they are.
func TestNormBars(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"a matched pair is one fence group", `<mi>‖</mi><mi>𝑢</mi><mi>‖</mi>`,
			"<mrow><mo fence='true' form='prefix' stretchy='false'>‖</mo><mi>𝑢</mi>" +
				"<mo fence='true' form='postfix' stretchy='false'>‖</mo></mrow>"},
		{"a pair after an italic factor is still one group", `<mi>𝜌</mi><mi>‖</mi><mi>𝐵</mi><mi>‖</mi>`,
			"<mi>𝜌</mi><mrow><mo fence='true' form='prefix' stretchy='false'>‖</mo><mi>𝐵</mi>" +
				"<mo fence='true' form='postfix' stretchy='false'>‖</mo></mrow>"},
		{"a lone bar stays a fixed operator", `<mi>‖</mi><mi>𝑢</mi>`,
			`<mo stretchy='false'>‖</mo><mi>𝑢</mi>`},
		{"an unmatched closing bar stays a fixed operator", `<mi>𝑢</mi><mi>‖</mi>`,
			`<mi>𝑢</mi><mo stretchy='false'>‖</mo>`},
		{"a collector fence is left alone",
			`<mo fence="true" stretchy="true" symmetric="true">‖</mo><mi>𝑢</mi>` +
				`<mo fence="true" stretchy="true" symmetric="true">‖</mo>`,
			`<mo fence='true' stretchy='true' symmetric='true'>‖</mo><mi>𝑢</mi>` +
				`<mo fence='true' stretchy='true' symmetric='true'>‖</mo>`},
		{"a scripted closing bar is not paired", `<mi>‖</mi><mi>𝑢</mi><msup><mi>‖</mi><mn>2</mn></msup>`,
			`<mo stretchy='false'>‖</mo><mi>𝑢</mi><msup><mo stretchy='false'>‖</mo><mn>2</mn></msup>`},
		{"three bars pair only the first two", `<mi>‖</mi><mi>𝑢</mi><mi>‖</mi><mi>𝑣</mi><mi>‖</mi>`,
			"<mrow><mo fence='true' form='prefix' stretchy='false'>‖</mo><mi>𝑢</mi>" +
				"<mo fence='true' form='postfix' stretchy='false'>‖</mo></mrow><mi>𝑣</mi>" +
				`<mo stretchy='false'>‖</mo>`},
		{"a norm in a norm", `<mi>‖</mi><mi>‖</mi><mi>𝑢</mi><msub><mi>‖</mi><mi>𝑎</mi></msub><mo>+</mo><mi>‖</mi><mi>𝑣</mi><mi>‖</mi><msub><mi>‖</mi><mi>𝑐</mi></msub>`,
			"<mo stretchy='false'>‖</mo><mrow><mo stretchy='false'>‖</mo><mi>𝑢</mi><msub><mo stretchy='false'>‖</mo><mi>𝑎</mi></msub></mrow><mo>+</mo>" +
				"<mrow><mo fence='true' form='prefix' stretchy='false'>‖</mo><mi>𝑣</mi><mo fence='true' form='postfix' stretchy='false'>‖</mo></mrow>" +
				"<msub><mo stretchy='false'>‖</mo><mi>𝑐</mi></msub>"},
		{"the norm of a dot", `<mi>‖</mi><mo>⋅</mo><mi>‖</mi>`, "<mrow><mo fence='true' form='prefix' stretchy='false'>‖</mo><mo>⋅</mo>" +
			"<mo fence='true' form='postfix' stretchy='false'>‖</mo></mrow>"},
		{"the norm of a dot beside another", `<mi>‖</mi><mo>⋅</mo><msup><mi>‖</mi><mn>2</mn></msup><mo>+</mo><mi>𝑢</mi>`,
			"<mrow><mo stretchy='false'>‖</mo><mo>⋅</mo><msup><mo stretchy='false'>‖</mo><mn>2</mn></msup></mrow><mo>+</mo><mi>𝑢</mi>"},
		{"two norms", `<mi>‖</mi><mi>𝑢</mi><mi>‖</mi><mi>‖</mi><mi>𝑣</mi><mi>‖</mi>`, "<mrow><mo fence='true' form='prefix' stretchy='false'>‖</mo><mi>𝑢</mi>" +
			"<mo fence='true' form='postfix' stretchy='false'>‖</mo></mrow>" +
			"<mrow><mo fence='true' form='prefix' stretchy='false'>‖</mo><mi>𝑣</mi><mo fence='true' form='postfix' stretchy='false'>‖</mo></mrow>"},
		{"the parens inside a pair group with what they enclose",
			`<mi>‖</mi><mo lspace="0" rspace="0" stretchy="false">(</mo><mi>𝑥</mi>` +
				`<mo lspace="0" rspace="0" stretchy="false">)</mo><mi>‖</mi>`,
			"<mrow><mo fence='true' form='prefix' stretchy='false'>‖</mo>" +
				"<mrow><mo lspace='0' rspace='0' stretchy='false'>(</mo><mi>𝑥</mi>" +
				"<mo lspace='0' rspace='0' stretchy='false'>)</mo></mrow>" +
				"<mo fence='true' form='postfix' stretchy='false'>‖</mo></mrow>"},
		{"a pair around a stretchy fence stays two bars", `<mi>‖</mi><mo>(</mo><mi>𝑢</mi><mo>)</mo><mi>‖</mi>`,
			`<mo stretchy='false'>‖</mo><mo>(</mo><mi>𝑢</mi><mo>)</mo><mo stretchy='false'>‖</mo>`},
	}
	for _, test := range cases {
		if got := project(t, test.body); got != test.want {
			t.Errorf("%s:\n got %s\nwant %s", test.name, got, test.want)
		}
	}
}

// TestWedgeInScript: a wedge in a script is the wedge operator, not the word "and".
func TestWedgeInScript(t *testing.T) {
	if got := project(t, `<msubsup><mi>𝑋</mi><mi>𝑗</mi><mi>∧</mi></msubsup>`); got !=
		"<msubsup><mi>𝑋</mi><mi>𝑗</mi><mi intent='wedge'>∧</mi></msubsup>" {
		t.Errorf("wedge in a script: %s", got)
	}
	if got := project(t, `<mi>∧</mi>`); got != "<mi>∧</mi>" {
		t.Errorf("a wedge outside a script stays: %s", got)
	}
}
