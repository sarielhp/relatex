package mathml

import "testing"

func TestCollapseJoinedRelations(t *testing.T) {
	models := `<mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mspace width="-0.167em"/><mo lspace="0" rspace="0.278em">=</mo>`
	modelsWant := `<mo lspace="0.278em" rspace="0.278em" stretchy="false">⊨</mo>`
	bowtie := `<mo lspace="0.278em" rspace="0">▷</mo><mspace width="-0.167em"/><mo lspace="0" rspace="0.278em">◁</mo>`
	bowtieWant := `<mo lspace="0.278em" rspace="0.278em">⋈</mo>`
	for name, test := range map[string]struct{ source, want string }{
		"models": {
			source: `<math><mi>𝐴</mi>` + models + `<mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi>` + modelsWant + `<mi>𝐵</mi></math>`,
		},
		"bowtie": {
			source: `<math><mi>𝐴</mi>` + bowtie + `<mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi>` + bowtieWant + `<mi>𝐵</mi></math>`,
		},
		"positive kern": {
			source: `<math><mi>𝐴</mi><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mspace width="0.167em"/><mo lspace="0" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mspace width="0.167em"/><mo lspace="0" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
		},
		"adjacent operators": {
			source: `<math><mi>𝐴</mi><mo lspace="0" rspace="0" stretchy="false">|</mo><mo lspace="0.278em" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi><mo lspace="0" rspace="0" stretchy="false">|</mo><mo lspace="0.278em" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
		},
		"other equals spacing": {
			source: `<math><mi>𝐴</mi><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mspace width="-0.167em"/><mo lspace="0.278em" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mspace width="-0.167em"/><mo lspace="0.278em" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
		},
		"msup and second models": {
			source: `<math><mi>𝐴</mi><msup><mrow>` + models + `</mrow><mn>2</mn></msup><mrow>` + models + `</mrow><mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi><msup><mrow>` + modelsWant + `</mrow><mn>2</mn></msup><mrow>` + modelsWant + `</mrow><mi>𝐵</mi></math>`,
		},
		"no negative kern": {
			source: `<math><mi>𝐴</mi><mo>+</mo><mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi><mo>+</mo><mi>𝐵</mi></math>`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := CollapseJoinedRelations(test.source); got != test.want {
				t.Fatalf("CollapseJoinedRelations() = %s, want %s", got, test.want)
			}
		})
	}
}
