package mathexport

import (
	"strings"
	"testing"
)

const boxedMinus = `<mpadded width="9.298493pt"><mrow><mpadded width="9.298493pt"><mspace depth="0.9pt" height="6.9pt" width="0.000000pt"/><mpadded width="9.298493pt"><mrow><mo>−</mo></mrow></mpadded></mpadded></mrow></mpadded>`

func TestLongArrowsAreOneSign(t *testing.T) {
	for _, own := range []struct{ body, want, alt string }{
		{`<mi>X</mi><mspace width="0.278em"/>` + boxedMinus + `<mspace width="-0.167em"/><mo lspace="0" rspace="0.278em" stretchy="false">→</mo><mi>Y</mi>`,
			`<mo lspace='0' rspace='0.278em' stretchy='false'>⟶</mo>`, "X ⟶ Y"},
		{`<mi>X</mi><mo lspace="0.278em" rspace="0" stretchy="false">←</mo><mspace width="-0.167em"/>` + boxedMinus + `<mspace width="0.278em"/><mi>Y</mi>`,
			`<mo lspace='0.278em' rspace='0' stretchy='false'>⟵</mo>`, "X ⟵ Y"},
		{`<mi>X</mi><mo lspace="0.278em" rspace="0">←</mo><mspace width="-0.167em"/><mo lspace="0" rspace="0.278em">→</mo><mi>Y</mi>`,
			`<mo lspace='0.278em' rspace='0.278em' stretchy='false'>⟷</mo>`, "X ⟷ Y"},
		{`<mi>X</mi><mover><mrow>` + boxedMinus + `<mspace width="-0.167em"/><mo lspace="0.278em" rspace="0.278em">→</mo></mrow><mi>u</mi></mover><mi>Y</mi>`,
			`<mo lspace='0.278em' rspace='0.278em' stretchy='false'>⟶</mo>`, "X ⟶ ^uY"},
		{`<mi>X</mi><mover><mrow>` + boxedMinus + `<mspace width="-0.167em"/><mi>→</mi></mrow><mi>u</mi></mover><mi>Y</mi>`,
			`stretchy='false'>⟶</mo>`, "X ⟶ ^uY"},
	} {
		source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow>` + own.body + `</mrow></math>`
		if got := Project(ParsePaper(source)); !strings.Contains(got, own.want) || strings.Contains(got, "−") {
			t.Errorf("projected %s", got)
		}
		if got := AltText(ParsePaper(source)); got != own.alt {
			t.Errorf("alternative text %q, not %q", got, own.alt)
		}
	}
}

// Two arrows with a space between them, and a minus before an arrow, are two signs.
func TestOtherArrowsStayApart(t *testing.T) {
	for _, body := range []string{
		`<mo>←</mo><mspace width="1em"/><mo>→</mo>`, `<mo>−</mo><mo>→</mo>`, `<mo>−</mo><mspace width="-0.05em"/><mo>→</mo>`,
		`<mo rspace="0">←</mo><mspace width="-0.167em"/><mo lspace="0.278em" rspace="0">−</mo><mi>y</mi>`,
		`<mo>−</mo><mspace width="-0.167em"/><mo lspace="0.278em" rspace="0.278em">→</mo>`,
		`<mo>→</mo><mspace width="-0.167em"/><mo>→</mo>`, `<mo>−</mo><mspace width="-0.167em"/><mi>x</mi>`, `<mpadded width="1em"><mi>x</mi><mo>−</mo></mpadded><mspace width="-0.167em"/><mo>→</mo>`,
	} {
		if root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow>` + body + `</mrow></math>`); joinLongArrows(root) {
			t.Errorf("joined %s", root)
		}
	}
}
