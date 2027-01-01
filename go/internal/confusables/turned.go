package confusables

import (
	"math"
	"slices"
	"strings"
)

// TurnedRings are the signs that a turn makes into another one: each ring is one full turn against the clock, as the collector's.
var TurnedRings = strings.Fields("→↗↑↖←↙↓↘ ⇒⇗⇑⇖⇐⇙⇓⇘ ↔⤢↕⤡↔⤢↕⤡ □◇□◇□◇□◇ ■◆■◆■◆■◆ ⊢⊥⊣⊤ ⊨⫫⫤⫪ ⇔⇕⇔⇕ △◁▽▷ ▲◀▼▶ ▴◂▾▸ " +
	"⟶⟵ ⟹⟸ ↦↤ ∈∋ ⊂⊃ ⊏⊐ <> ≪≫ ≺≻ ⊲⊳ ⟨⟩ () [] {} ∧∨ ∩∪ ⊓⊔ ⋀⋁ ⋂⋃")

// OnTurnedRing is the sign that a turn by a part of the full circle makes of a sign.
func OnTurnedRing(sign string, part float64) (string, bool) {
	for _, ring := range TurnedRings {
		before, _, found := strings.Cut(ring, sign)
		if sign == "" || !found {
			continue
		}
		signs := []rune(ring)
		steps := float64(part * float64(len(signs)))
		if whole := math.Round(steps); math.Abs(steps-whole) < 0.01 {
			return string(signs[(len([]rune(before))+int(whole)+len(signs))%len(signs)]), true
		}
		return "", false
	}
	return "", false
}

// Turned reports whether a turn, by any part of the circle, makes one sign of the other.
func Turned(sign, other string) bool {
	return sign != "" && other != "" && sign != other && slices.ContainsFunc(TurnedRings, func(ring string) bool {
		return strings.Contains(ring, sign) && strings.Contains(ring, other)
	})
}
