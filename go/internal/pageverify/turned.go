package pageverify

import (
	"math"
	"strconv"
	"strings"
)

// The signs that a turn (\rotatebox) makes into another sign: each ring is one full turn against the clock.
var turnRings = strings.Fields("→↗↑↖←↙↓↘ ⇒⇗⇑⇖⇐⇙⇓⇘ ↔⤢↕⤡↔⤢↕⤡ □◇□◇□◇□◇ ■◆■◆■◆■◆ ⊢⊥⊣⊤ ⊨⫫⫤⫪ ⇔⇕⇔⇕ △◁▽▷ ▲◀▼▶ ▴◂▾▸ " +
	"⟶⟵ ⟹⟸ ↦↤ ∈∋ ⊂⊃ ⊏⊐ <> ≪≫ ≺≻ ⊲⊳ ⟨⟩ () [] {} ∧∨ ∩∪ ⊓⊔ ⋀⋁ ⋂⋃")

// turnedAccents are the arrows over a letter, which the collector has by other names (papers4/1097: \vec turned by half a circle).
const turnedAccents = "\u20d7\u20d6"

// turned is the sign that a sign painted under a turn looks like, also one that is mirrored before, and whether there is one. A mirrored sign
// tilted by less than a quarter looks most like the mirrored one.
func turned(sign string, matrix [4]float64) (string, bool) {
	a, b := matrix[0], matrix[1]
	if math.Abs(math.Hypot(a, b)-1) > 0.001 {
		return sign, false
	}
	if math.Abs(a-matrix[3]) < 0.001 && math.Abs(b+matrix[2]) < 0.001 {
		return onRing(sign, math.Atan2(b, a)/(2*math.Pi))
	}
	image := mirrorImages.Replace(sign)
	if math.Abs(a+matrix[3]) > 0.001 || math.Abs(b-matrix[2]) > 0.001 || image == sign && !strings.Contains(sameMirrored, sign) {
		return sign, false
	}
	part := math.Atan2(-b, -a) / (2 * math.Pi)
	if found, ok := onRing(image, part); ok || math.Abs(part) > 0.249 {
		return found, ok
	}
	return image, true
}

// onRing is the sign that a turn by a part of the full circle makes of a sign.
func onRing(sign string, part float64) (string, bool) {
	if sign == "⟂" {
		sign = "⊥"
	}
	for _, ring := range append([]string{turnedAccents}, turnRings...) {
		before, _, found := strings.Cut(ring, sign)
		if !found {
			continue
		}
		signs := []rune(ring)
		steps := float64(part * float64(len(signs)))
		whole := math.Round(steps)
		if math.Abs(steps-whole) > 0.01 {
			return sign, false
		}
		at := (len([]rune(before)) + int(whole) + len(signs)) % len(signs)
		return string(signs[at]), true
	}
	return sign, false
}

// turnedAlone is whether a glyph (counted from 1) is turned and the ones beside it are not turned with it: a table printed sideways stands
// upright on the page, and so do its signs. Two signs beside each other on the page's own line are turned one by one.
func (m matrices) turnedAlone(place int, columns glyphColumns) bool {
	own, ok := m[strconv.Itoa(place)]
	if !ok {
		return false
	}
	for _, other := range []int{place - 1, place + 1} {
		if beside, known := m[strconv.Itoa(other)]; known && beside == own && !columns.sideBySide(max(place, other)-1) {
			return false
		}
	}
	return true
}

// sideBySide: a glyph (counted from 0) stands to the right of the one before it, on its line. The next one of a text turned as a whole is
// above or below it, or to its left.
func (c glyphColumns) sideBySide(index int) bool {
	if index >= len(c.DX) || index >= len(c.DY) {
		return false
	}
	across, down := float64(c.DX[index])/spPerBP, math.Abs(float64(c.DY[index]))/spPerBP
	return down < 3 && across > 2*down
}

// asTurned is a glyph turned alone as the sign it looks like, around the middle it is painted at.
func (g glyph) asTurned(sign string) glyph {
	m := *g.matrix
	width, x, y := g.Right-g.Left, float64((g.Right-g.Left)/2), float64((g.Line-g.Top-(g.Bottom-g.Line))/2)
	high := g.Bottom - g.Top
	middle := g.Left + float64(m[0]*x) + float64(m[2]*y)
	raised := float64(m[1]*x) + float64(m[3]*y) - y
	half := float64((math.Abs(float64(m[0]*width)) + math.Abs(float64(m[2]*high))) / 2)
	g.Text, g.matrix = sign, nil
	g.Left, g.Right = middle-half, middle+half
	g.Top, g.Bottom, g.Line = g.Top-raised, g.Bottom-raised, g.Line-raised
	return g
}
