package mathexport

import (
	"strings"
	"testing"
)

func TestMeaningCandidates(t *testing.T) {
	cases := []struct{ mathml, want string }{
		{`<math><mi>x</mi></math>`, ""},
		{`<math><mrow><mo>|</mo><mi>x</mi><mo>|</mo></mrow></math>`, ""},
		{`<math><mrow><mi>H</mi><mo>(</mo><mi>X</mi><mo>|</mo><mi>Y</mi><mo>)</mo></mrow></math>`, "0.3:bar"},
		{`<math><mrow><mo>‖</mo><mo>·</mo><mo>‖</mo></mrow></math>`, "0:bar"},
		{`<math><mrow><msup><mi>H</mi><mn>1</mn></msup><mo>(</mo><mi>Ω</mi><mo>)</mo></mrow></math>`, "0.0:script"},
		{`<math><msup><mi>A</mi><mn>2</mn></msup></math>`, ""},
		{`<math><mrow><msup><mi>H</mi><mn>2</mn></msup><mo>(</mo><mi>Ω</mi><mo>)</mo></mrow></math>`, "0.0:script"},
		{`<math><msup><mi>Y</mi><mi>T</mi></msup></math>`, "0:postfix-mark"},
		{`<math><msup><mi>P</mi><mo>♯</mo></msup></math>`, "0:postfix-mark"},
		{`<math><mrow><mi>G</mi><mo>⊨</mo><mi>ψ</mi></mrow></math>`, "0.1:turnstile"},
		{`<math><msub><mo>⋅</mo><mo>∨</mo></msub></math>`, "0:scripted-operator"},
		{`<math><msub><mi>𝔼</mi><mi>ℚ</mi></msub></math>`, "0:blackboard-operator"},
		{`<math><mrow><mi>ℙ</mi><mo>{</mo><mi>A</mi><mo>}</mo></mrow></math>`, "0.0:blackboard-operator"},
		{`<math><msub><mi>x</mi><mi>i</mi></msub></math>`, ""},
		{`<math><msub><mi>X</mi><mi>S</mi></msub></math>`, ""},
	}
	for _, tc := range cases {
		gotCandidates := MeaningCandidates(ParseRaw(tc.mathml))
		parts := make([]string, 0, len(gotCandidates))
		for _, candidate := range gotCandidates {
			parts = append(parts, candidate.Path+":"+candidate.Kind)
		}
		if got := strings.Join(parts, ","); got != tc.want {
			t.Errorf("MeaningCandidates(%q) = %q, want %q", tc.mathml, got, tc.want)
		}
	}
}

func TestNodeAt(t *testing.T) {
	root := ParseRaw(`<math><mrow><mi>a</mi><mi>b</mi></mrow></math>`)
	cases := []struct {
		path     string
		wantNil  bool
		wantName string
		wantText string
	}{
		{"", false, "math", ""},
		{"0", false, "mrow", ""},
		{"0.1", false, "mi", "b"},
		{"0.2", true, "", ""},
		{"1", true, "", ""},
		{"-1", true, "", ""},
		{"x", true, "", ""},
		{"0.", true, "", ""},
	}
	for _, tc := range cases {
		node := NodeAt(root, tc.path)
		if tc.wantNil {
			if node != nil {
				t.Errorf("NodeAt(root, %q) = %v, want nil", tc.path, node)
			}
			continue
		}
		if node == nil {
			t.Errorf("NodeAt(root, %q) = nil, want %s", tc.path, tc.wantName)
			continue
		}
		if node.Name != tc.wantName {
			t.Errorf("NodeAt(root, %q).Name = %q, want %q", tc.path, node.Name, tc.wantName)
		}
		if got := strings.TrimSpace(strings.Join(node.Texts(), "")); got != tc.wantText {
			t.Errorf("NodeAt(root, %q) text = %q, want %q", tc.path, got, tc.wantText)
		}
	}
}
