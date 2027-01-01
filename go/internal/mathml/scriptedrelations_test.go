package mathml

import "testing"

// \models_e, \bowtie^+ and \not\models_e (papers6/0519, papers3/0593): the scripts stand on the second piece.
func TestRewriteJoinsScriptedRelations(t *testing.T) {
	const bar, equals = `<mo lspace="0.278em" rspace="0" stretchy="false">|</mo><mspace width="-0.167em"/>`, `<mo lspace="0" rspace="0.278em">=</mo>`
	for source, want := range map[string]string{
		`<math><mspace width="0.278em"/><mrow><mo lspace="0" rspace="0" stretchy="false">|</mo><mspace width="-0.167em"/><mo>=</mo></mrow></math>`:   `<math><mspace width="0.278em"/><mo lspace="0" rspace="0" stretchy="false">⊨</mo></math>`,
		`<math>` + bar + `<msub>` + equals + `<mi>e</mi></msub></math>`:                                                                              `<math><msub><mo lspace="0.278em" rspace="0.278em" stretchy="false">⊨</mo><mi>e</mi></msub></math>`,
		`<math><mo lspace="0.278em" rspace="0">▷</mo><mspace width="-0.167em"/><msup><mo lspace="0" rspace="0.278em">◁</mo><mi>e</mi></msup></math>`: `<math><msup><mo lspace="0.278em" rspace="0.278em">⋈</mo><mi>e</mi></msup></math>`,
		`<math><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><msub>` + equals + `<mi>e</mi></msub></math>`:                                  `<math><mo lspace="0.278em" rspace="0" stretchy="false">|</mo><msub>` + equals + `<mi>e</mi></msub></math>`,
		`<math>` + bar + `<mfrac>` + equals + `<mi>e</mi></mfrac></math>`:                                                                            `<math>` + bar + `<mfrac>` + equals + `<mi>e</mi></mfrac></math>`,
	} {
		if got := Rewrite(source); got != want {
			t.Errorf("Rewrite(%s) = %s, want %s", source, got, want)
		}
		if before := RewriteAsBefore(source); before != source {
			t.Errorf("RewriteAsBefore(%s) = %s", source, before)
		}
	}
}
