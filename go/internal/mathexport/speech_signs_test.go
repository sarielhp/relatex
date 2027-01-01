package mathexport

import "testing"

// Signs a speech engine would read otherwise carry their words.
func TestSpeechOfSigns(t *testing.T) {
	const slash = "\u0338"
	for text, want := range map[string]string{
		"⊨": "models", "⊭": "does-not-model", "⊧" + slash: "does-not-model", "⊞": "box-plus", "⊠": "box-times", "⋆": "star", "⪯": "precedes-or-is-equal-to", "⋊": "semidirect-product", "⋉": "",
		"⊧": "", "⊢": "", "∤": "", "≪": "",
		"≪" + slash: "not-much-less-than", "⊥" + slash: "not-perpendicular-to", "𝐷" + slash: "slashed-capital-D", "0" + slash: "slashed-zero",
		"⟹" + slash: "not-long-right-double-arrow", "⨝" + slash: "struck-out-sign", "⪷" + slash: "not-precedes-above-almost-equal-to", "□→": "box-right-arrow", "≦" + slash: "not-less-than-or-equal-to",
		"≧" + slash: "not-greater-than-or-equal-to", "⫅" + slash: "not-subset-of-or-equal-to", "⫆" + slash: "not-superset-of-or-equal-to",
	} {
		node := &Node{Name: "mo"}
		node.SetText(text)
		speechToken(node)
		if got, _ := node.Attribute("intent"); got != want {
			t.Errorf("%s reads %q, want %q", text, got, want)
		}
	}
}

// The h of ∫_0^h and of a label over an arrow, which have a margin of their own, is a letter as any other.
func TestItalicHWithAMargin(t *testing.T) {
	for source, want := range map[string]string{
		`<mi style="margin-inline-end:var(--after-integral)">ℎ</mi>`: `<mi style="margin-inline-end:var(--after-integral)">h</mi>`,
		`<mi mathvariant="normal">ℎ</mi>`:                            `<mi mathvariant="normal">ℎ</mi>`,
	} {
		node := ParseRaw(source)
		speechToken(node)
		if got := node.String(); got != ParseRaw(want).String() {
			t.Errorf("%s: got %s", source, got)
		}
	}
}
