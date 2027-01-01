package mathml

import "testing"

func TestCollapseJoinedRelationsOuterSpacing(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "models left outer spacing suppressed",
			source: `<math><mi>𝐴</mi><mo lspace="0" rspace="0" stretchy="false">|</mo><mspace width="-0.167em"/><mo lspace="0" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi><mo lspace="0" rspace="0.278em" stretchy="false">⊨</mo><mi>𝐵</mi></math>`,
		},
		{
			name:   "models right outer spacing suppressed",
			source: `<math><mi>𝐴</mi><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mspace width="-0.167em"/><mo lspace="0" rspace="0">=</mo><mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi><mo lspace="0.278em" rspace="0" stretchy="false">⊨</mo><mi>𝐵</mi></math>`,
		},
		{
			name:   "bowtie outer spacing",
			source: `<math><mi>𝐴</mi><mo lspace="0" rspace="0">▷</mo><mspace width="-0.167em"/><mo lspace="0" rspace="0.278em">◁</mo><mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi><mo lspace="0" rspace="0.278em">⋈</mo><mi>𝐵</mi></math>`,
		},
		{
			name:   "models inner rspace non-zero",
			source: `<math><mi>𝐴</mi><mo lspace="0.278em" rspace="0.1em" stretchy="false">|</mo><mspace width="-0.167em"/><mo lspace="0" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi><mo lspace="0.278em" rspace="0.1em" stretchy="false">|</mo><mspace width="-0.167em"/><mo lspace="0" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
		},
		{
			name:   "models second lspace non-zero",
			source: `<math><mi>𝐴</mi><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mspace width="-0.167em"/><mo lspace="0.1em" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
			want:   `<math><mi>𝐴</mi><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mspace width="-0.167em"/><mo lspace="0.1em" rspace="0.278em">=</mo><mi>𝐵</mi></math>`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := CollapseJoinedRelations(test.source); got != test.want {
				t.Fatalf("CollapseJoinedRelations() = %s, want %s", got, test.want)
			}
		})
	}
}
