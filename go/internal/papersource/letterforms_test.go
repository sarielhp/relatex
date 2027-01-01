package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestEpsilonsAsPrinted(t *testing.T) {
	type glyph struct{ text, font string }
	round, varied, lunate := glyph{"ε", "zptmcm7m"}, glyph{"ε", "cmmi10"}, glyph{"ϵ", "cmmi10"}
	for name, test := range map[string]struct {
		printed []glyph
		want    string
	}{
		"Times has the round one only":        {[]glyph{round}, "<mi>𝜀</mi><mi mathvariant=\"normal\">ε</mi>"},
		"Computer Modern has both":            {[]glyph{lunate, varied}, "<mi>𝜖</mi><mi mathvariant=\"normal\">ϵ</mi>"},
		"a round one of Computer Modern":      {[]glyph{varied}, "<mi>𝜖</mi><mi mathvariant=\"normal\">ϵ</mi>"},
		"a display with the forms of two":     {[]glyph{round, lunate}, "<mi>𝜖</mi><mi mathvariant=\"normal\">ϵ</mi>"},
		"a formula without a printed epsilon": {nil, "<mi>𝜖</mi><mi mathvariant=\"normal\">ϵ</mi>"},
	} {
		letters := &formulaLetters{epsilons: map[int64]epsilonForms{}}
		for _, printed := range test.printed {
			letters.epsilon(3, printed.text, printed.font)
		}
		before := "<mi>𝜖</mi><mi mathvariant=\"normal\">ϵ</mi>"
		source := before
		node := &paperdoc.Node{MathML: &source}
		letters.writeEpsilons(node, []int64{3})
		if *node.MathML != test.want {
			t.Errorf("%s: %s", name, *node.MathML)
		}
		if changed := test.want != before; changed != (node.MathMLFormer == before) {
			t.Errorf("%s: the former formula is %q", name, node.MathMLFormer)
		}
	}
}
