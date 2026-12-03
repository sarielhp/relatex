package paperdoc

import (
	"strings"
	"testing"
)

// A formula glyph without a Unicode mapping is declared whether it reaches MathML as a control character
// (MnSymbol's raw slots) or as the U+FFFD the collector wrote (marvosym's \NoWash in \text, slides:0027).
func TestUnmappedMathGlyphsAreDeclared(t *testing.T) {
	for _, mathml := range []string{"<mtext>\u0089</mtext>", "<mtext>�</mtext>"} {
		b := degradeBuilder(t)
		got := b.mappedMathML(mathml)
		if got != "<mtext>�</mtext>" {
			t.Fatalf("mapped %q: %q", mathml, got)
		}
		if lines := strings.Join(b.diagnostics.Lines("whatever"), "\n"); !strings.Contains(lines, "math.unmapped_glyph") {
			t.Fatalf("%q not declared: %s", mathml, lines)
		}
	}
	plain := degradeBuilder(t)
	plain.mappedMathML("<mi>x</mi>")
	if len(plain.diagnostics.Entries()) != 0 {
		t.Fatalf("a mapped formula declares nothing: %v", plain.diagnostics.Entries())
	}
}
