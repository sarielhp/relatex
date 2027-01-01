package mathexport

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// TeX raises the superscript of a letter with an accent as if the accent were not there; a browser raises it from the top of the
// accent, so that the exponent of \dot W^s stood 0.7 em over the line and not 0.4 em. The page takes the accent from the height of
// such a letter; its ink stays. A line (\overline) or an arrow as long as the letter is no accent but a box to TeX, which raises the
// superscript from its top as the browser does (papers3/0853).

// accentHeight is what an accent, and the room under it, add to a capital: 0.42 em, and the gap under a wide one (gapOver); less over a
// small letter, whose exponent does not come lower than the browser's least height. Room is what of it stands over the exponent, for a
// bar above both.
func accentHeight(gap string) (height, room string) {
	if gap != "" {
		return "margin-top:-0.55em", "padding-top:0.4em"
	}
	return "margin-top:-0.42em", "padding-top:0.27em"
}

// levelSuperscripts gives every accent over one letter its style when the letter has a superscript. It is the last step of a formula:
// reading it aloud puts an accent over an empty box, and a letter with its subscript, into the base of the superscript.
func levelSuperscripts(math *Node) {
	for _, accented := range math.Descendants() {
		if accented.Name != "mover" || accented.Get("accent") != "true" || len(accented.Elements()) != 2 {
			continue
		}
		accent := accented.Elements()[1]
		style := accent.Get("style")
		if accent.Name != "mo" || !strings.Contains(style, "font-family:") || accent.Get("stretchy") == "true" && strings.Contains(boxedSigns, tokenString(accent)) {
			continue
		}
		inner := innerAccent(accented)
		if inner != nil {
			appendStyle(inner.Elements()[1], innerAccentHeight)
		}
		levelSuperscript(accented, accent, inner, markedGap(style))
	}
}

// An accent over an accented letter stands as near to the lower accent as TeX sets it (\dot{\bar T}, papers4/0996): the lower one gives 0.09 em
// of its height away, or \bar{\bar x} would be one bar (papers6/0926). The superscript then leaves out what is left of both.
const (
	innerAccentHeight  = "margin-top:-0.09em"
	doubleAccentHeight = "margin-top:-0.81em"
	doubleAccentRoom   = "padding-top:0.66em"
)

// innerAccent is the accented letter, or the accent over an empty box, that another accent stands over; nil for none, and for a sign
// as long as the letter.
func innerAccent(accented *Node) *Node {
	base := accented.Elements()[0]
	for len(base.Elements()) == 1 && (base.Name == "mstyle" || base.Name == "mrow") {
		base = base.Elements()[0]
	}
	if base.Name != "mover" || base.Get("accent") != "true" || len(base.Elements()) != 2 {
		return nil
	}
	if sign := base.Elements()[1]; sign.Name != "mo" || sign.Get("stretchy") == "true" || !strings.Contains(sign.Get("style"), "font-family:") {
		return nil
	}
	return base
}

// boxedSigns are the signs that TeX sets over a letter as a box when they are as long as the letter.
const boxedSigns = "‾¯→←↔"

// markedGap is the gap markAccent gave a wide accent, "" for none.
func markedGap(style string) string {
	if strings.Contains(style, "margin-bottom:"+signGap) {
		return signGap
	}
	return ""
}

// levelSuperscript does so for one accent. Under the bar of a fraction or a root the letter with its superscript has room for the
// accent, which would touch the bar.
func levelSuperscript(accented, accent, inner *Node, gap string) {
	height, room := accentHeight(gap)
	signs := []*Node{accent}
	if inner != nil {
		height, room = doubleAccentHeight, doubleAccentRoom
		signs = append(signs, inner.Elements()[1])
		if len(inner.Elements()[0].Texts()) > 0 {
			return
		}
	}
	script := accentedScript(accented, signs)
	if script == nil {
		return
	}
	appendStyle(accent, height)
	for node := script; node.Parent != nil; node = node.Parent {
		switch parent := node.Parent; {
		case parent.Name == "msqrt" || parent.Name == "mroot", parent.Name == "mfrac" && parent.Elements()[0] != node:
			appendStyle(script, room)
			return
		}
	}
}

// accentedScript is the superscript of the one letter an accent stands over. The package accents sets the accent over an empty box and
// the letter after it, in one row (papers2/0482); the letter may have its subscript first (\tilde\nu_1^2, papers3/0846).
// Over a letter in a box of its own the accent counts in TeX too: the superscript of \tilde{\bm Q} stands over it, that of a small
// letter no higher than any other (\hat{\bm g}^T, \widetilde{w_i}^2, papers5/1242, papers5/1318).
func accentedScript(accented *Node, signs []*Node) *Node {
	node := accented
	base := accented.Elements()[0]
	small := smallLetter(base)
	if base.Name != "mi" && !small {
		if len(base.Texts()) > 0 || slices.ContainsFunc(base.Descendants(), func(part *Node) bool { return len(part.Texts()) > 0 && !slices.Contains(signs, part) }) {
			return nil
		}
		for node.Parent != nil && node.Parent.Name == "mrow" {
			node = node.Parent
		}
	}
	if !small && !holdsOneLetter(node, signs) {
		return nil
	}
	if parent := node.Parent; parent != nil && parent.Name == "msub" && parent.Elements()[0] == node {
		node = parent
	}
	script := node.Parent
	if script == nil || script.Name != "msup" && script.Name != "msubsup" || script.Elements()[0] != node {
		return nil
	}
	return script
}

// holdsOneLetter is whether a part of a formula holds one letter and nothing else but its accents.
func holdsOneLetter(node *Node, signs []*Node) bool {
	letters := 0
	for _, token := range node.Descendants() {
		text := strings.Join(token.Texts(), "")
		if slices.Contains(signs, token) || !slices.Contains(tokens, token.Name) || text == "" {
			continue
		}
		if token.Name != "mi" || len([]rune(text)) != 1 {
			return false
		}
		letters++
	}
	return letters == 1
}

// smallLetters are as high as an x: TeX sets their accents, and the superscripts beside those, no higher than it does without a box.
const smallLetters = "acegmnopqrsuvwxyzαγεηικμνοπρςστυχωϵ"

// smallLetter is whether a base is one small letter in a box, or one with a subscript.
func smallLetter(base *Node) bool {
	for {
		inked := slices.DeleteFunc(slices.Clone(base.Elements()), func(part *Node) bool { return part.Name == "mspace" })
		switch base.Name {
		case "mi":
			text := mathml.PlainLetters(tokenString(base))
			return len([]rune(text)) == 1 && strings.Contains(smallLetters, text)
		case "mrow", "mstyle", "mpadded":
			if len(inked) != 1 {
				return false
			}
		case "msub":
		default:
			return false
		}
		if len(inked) == 0 {
			return false
		}
		base = inked[0]
	}
}
