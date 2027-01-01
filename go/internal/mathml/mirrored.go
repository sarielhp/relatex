package mathml

import "unicode/utf8"

// mirrorPairs are the signs whose mirrored form is a sign of its own, two by two, as in tex/relatex-external-boxes.lua (decision 231).
const mirrorPairs = `∈∋∉∌⊂⊃⊄⊅⊆⊇⊈⊉⊊⊋⊏⊐⊑⊒<>≮≯≤≥≰≱⩽⩾≪≫≺≻⪯⪰≼≽≲≳⊢⊣⊨⫤⊲⊳⊴⊵◁▷()[]{}⟨⟩→←⟶⟵⇒⇐↛↚⇏⇍⟹⟸↦↤↪↩↠↞⇀↼⇁↽↗↖↘↙¬⌐⋉⋊⋋⋌`

// Mirrored is the sign a sign looks like when it is printed mirrored (\reflectbox), itself when it has no such form.
func Mirrored(sign string) string {
	if utf8.RuneCountInString(sign) != 1 {
		return sign
	}
	pairs := []rune(mirrorPairs)
	for at, char := range pairs {
		if string(char) == sign {
			return string(pairs[at^1])
		}
	}
	return sign
}
