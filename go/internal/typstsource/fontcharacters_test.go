package typstsource

import (
	"strings"
	"testing"
)

// The characters that Typst's own fonts lack are named, and the command at the head of main.typ is the one that prints them.
func TestCharactersOfSystemFonts(t *testing.T) {
	root := "../../.."
	source := header + "\nA ball ⚽ and 𝔼 ≤ ⊔ \u2a7d, the comma \uff0c, a picture #image(\"a.svg\", alt: \"的 \\\" 用\") ⚽ é\u0301\n// 一\n"
	found := systemCharacters(root, source, "表")
	if found.String() != "⚽ \uff0c 表" {
		t.Errorf("found %q", found.String())
	}
	main := found.withSystemFonts(source)
	if strings.Contains(main, "--ignore-system-fonts") || !strings.Contains(main, "prints ⚽ \uff0c 表, which Typst's own fonts lack.\n\n#import") {
		t.Errorf("head:\n%s", main[:300])
	}
	if none := systemCharacters(root, "α ∑ ⟨ 𝒜 ﬁ — “x” □ ∎ ✓ ×"); len(none) > 0 || none.withSystemFonts(source) != source {
		t.Errorf("found %q", none.String())
	}
	many := make(SystemCharacters, 20)
	for i := range many {
		many[i] = rune('一' + i)
	}
	if got := many.String(); !strings.HasSuffix(got, " and 8 more") {
		t.Errorf("named %q", got)
	}
}
