package paperdoc

import (
	"strings"
	"testing"
)

func TestBuildMathTypedCollapsesJoinedRelations(t *testing.T) {
	cases := []struct {
		name    string
		formula string
		want    []string
		avoid   []string
	}{
		{
			name:    "joined",
			formula: `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>M</mi><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mspace width="-0.167em"/><mo lspace="0" rspace="0.278em">=</mo><mi>x</mi></math>`,
			want:    []string{`⊨`},
			avoid:   []string{`<mspace width="-`},
		},
		{
			name:    "separate",
			formula: `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>M</mi><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mo lspace="0" rspace="0.278em">=</mo><mi>x</mi></math>`,
			want:    []string{`>|</mo>`, `>=</mo>`},
			avoid:   []string{`⊨`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := &builder{nodes: map[string]*Node{}, identity: Identity{InputSHA256: "test"}, displayed: map[string]bool{}, reading: readingOf(map[string]any{"math_rows": []any{}})}
			b.buildMathTyped(map[int64][]string{1: {tc.formula}}, []MathOccurrenceIn{{ID: "m1", Formula: 1}})
			stored := ""
			for _, id := range b.order {
				if b.nodes[id].Map()["type"] == "math" {
					if b.nodes[id].MathML != nil {
						stored = *b.nodes[id].MathML
					}
				}
			}
			for _, want := range tc.want {
				if !strings.Contains(stored, want) {
					t.Errorf("stored MathML %q does not contain %q", stored, want)
				}
			}
			for _, avoid := range tc.avoid {
				if strings.Contains(stored, avoid) {
					t.Errorf("stored MathML %q contains %q", stored, avoid)
				}
			}
		})
	}
}
