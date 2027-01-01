package mathexport

import (
	"strings"
	"testing"
)

func TestPlainLettersStrippedTyped(t *testing.T) {
	const body = `<mrow><mi mathvariant="normal" data-relatex-plain="true">X</mi><mi mathvariant="normal" data-relatex-plain="true">A</mi></mrow>`
	const want = "<mrow><mi mathvariant='normal'>X</mi><mo>\u2062</mo><mi mathvariant='normal'>A</mi></mrow>"
	src := speechMath + body + "</math>"
	outputs := []string{
		ProjectFormulaTyped(ParsePaper(src), "", "", nil),
		ProjectPageTyped(ParsePaper(src), "", "", nil),
	}
	for _, got := range outputs {
		if strings.Contains(got, "data-relatex-plain") {
			t.Errorf("plain mark reached page: %s", got)
		}
		if !strings.Contains(got, want) {
			t.Errorf("plain letters did not remain separate: %s, want %s", got, want)
		}
	}
}
