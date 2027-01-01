package mathml

import "testing"

func TestLetterIdentifiers(t *testing.T) {
	for name, test := range map[string]struct{ source, want string }{
		"stackrel over a letter": {
			source: `<math><mover><mo lspace="0.278em" movablelimits="false" rspace="0.278em">𝑝</mo>` +
				`<mo lspace="0" rspace="0" stretchy="false">→</mo></mover></math>`,
			want: `<math><mrow><mspace width="0.278em"/><mover><mi>𝑝</mi><mo lspace="0" rspace="0" stretchy="false">→</mo></mover><mspace width="0.278em"/></mrow></math>`,
		},
		"mathop of a Greek letter": {
			source: `<math><mo>𝜇</mo></math>`,
			want:   `<math><mi>𝜇</mi></math>`,
		},
		"double-struck letter": {
			source: `<math><munder><mo movablelimits="true">𝔼</mo><mi>𝑥</mi></munder></math>`,
			want:   `<math><munder><mi movablelimits="true">𝔼</mi><mi>𝑥</mi></munder></math>`,
		},
		"operator with a script": {
			source: `<math><mi>𝑎</mi><msub><munder><mo lspace="0.167em" rspace="0">𝔼</mo><mi>𝑥</mi></munder><mi>𝑏</mi></msub></math>`,
			want:   `<math><mi>𝑎</mi><mrow><mspace width="0.167em"/><msub><munder><mi>𝔼</mi><mi>𝑥</mi></munder><mi>𝑏</mi></msub></mrow></math>`,
		},
		"large operator": {
			source: `<math><munder><mo movablelimits="true">∑</mo><mi>𝑖</mi></munder></math>`,
			want:   `<math><munder><mo movablelimits="true">∑</mo><mi>𝑖</mi></munder></math>`,
		},
		"relation arrow": {
			source: `<math><mi>𝑎</mi><mo lspace="0.278em" rspace="0.278em">→</mo><mi>𝑏</mi></math>`,
			want:   `<math><mi>𝑎</mi><mo lspace="0.278em" rspace="0.278em">→</mo><mi>𝑏</mi></math>`,
		},
		"two letters": {
			source: `<math><mo>𝑎𝑏</mo></math>`,
			want:   `<math><mo>𝑎𝑏</mo></math>`,
		},
		"plain ASCII letter": {
			source: `<math><mo>p</mo></math>`,
			want:   `<math><mo>p</mo></math>`,
		},
		"identifier": {
			source: `<math><mi>𝑝</mi></math>`,
			want:   `<math><mi>𝑝</mi></math>`,
		},
		"mover and mo names": {
			source: `<math><mover><mi>𝜈</mi><mo>‾</mo></mover></math>`,
			want:   `<math><mover><mi>𝜈</mi><mo>‾</mo></mover></math>`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := LetterIdentifiers(test.source); got != test.want {
				t.Fatalf("LetterIdentifiers(%q)\n got %q\nwant %q", test.source, got, test.want)
			}
		})
	}
}
