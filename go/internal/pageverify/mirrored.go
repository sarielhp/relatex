package pageverify

import "strings"

// mirrorMatrix prints a sign from right to left (\reflectbox).
var mirrorMatrix = [4]float64{-1, 0, 0, 1}

// The signs that look like another one when they are printed mirrored, and those that look the same.
var (
	mirrorImages = strings.NewReplacer(
		"∈", "∋", "∋", "∈", "∉", "∌", "∌", "∉", "⊂", "⊃", "⊃", "⊂", "⊄", "⊅", "⊅", "⊄", "⊆", "⊇", "⊇", "⊆", "⊈", "⊉", "⊉", "⊈", "⊊", "⊋", "⊋", "⊊", "⊏", "⊐", "⊐", "⊏",
		"⊑", "⊒", "⊒", "⊑", "<", ">", ">", "<", "≮", "≯", "≯", "≮", "≤", "≥", "≥", "≤", "≰", "≱", "≱", "≰", "⩽", "⩾", "⩾", "⩽", "≪", "≫", "≫", "≪", "≺", "≻", "≻", "≺",
		"⪯", "⪰", "⪰", "⪯", "≼", "≽", "≽", "≼", "≲", "≳", "≳", "≲", "⊢", "⊣", "⊣", "⊢", "⊨", "⫤", "⫤", "⊨", "⊲", "⊳", "⊳", "⊲", "⊴", "⊵", "⊵", "⊴", "◁", "▷", "▷", "◁",
		"(", ")", ")", "(", "[", "]", "]", "[", "{", "}", "}", "{", "⟨", "⟩", "⟩", "⟨", "→", "←", "←", "→", "⟶", "⟵", "⟵", "⟶", "⇒", "⇐", "⇐", "⇒", "↛", "↚", "↚", "↛",
		"⇏", "⇍", "⇍", "⇏", "⟹", "⟸", "⟸", "⟹", "↦", "↤", "↤", "↦", "↪", "↩", "↩", "↪", "↠", "↞", "↞", "↠", "⇀", "↼", "↼", "⇀", "⇁", "↽", "↽", "⇁", "↗", "↖", "↖", "↗",
		"↘", "↙", "↙", "↘", "¬", "⌐", "⌐", "¬", "⋉", "⋊", "⋊", "⋉", "⋋", "⋌", "⋌", "⋋", "\u20d7", "\u20d6", "\u20d6", "\u20d7")
	sameMirrored = "AHIMOTUVWXYovwx08Δ=≠+−-±∓×⋅·∗*∘∙•|∥∣:.≡∩∪∧∨⊕⊗⊙⊥⟂⊤∞↔⇔↑↓⇑⇓↕⇕□◇■◆△▽▲▼▴▾⊓⊔⋀⋁⋂⋃⫫⫪\u0338"
)

// mirrored is what a sign printed mirrored looks like; one that looks like no other is named, for the page has nothing like it.
func mirrored(sign string) string {
	if image := mirrorImages.Replace(sign); image != sign || strings.Contains(sameMirrored, sign) {
		return image
	}
	return "mirrored " + sign
}
