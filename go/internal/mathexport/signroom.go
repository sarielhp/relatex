package mathexport

import (
	"fmt"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Chrome reserves the width of the largest form a sign has. After a root it leaves the difference to the sign it chose, 0.22 em for a root
// over small letters and 0.06 em for any other, and the subscript of a displayed integral, which stands under the slant of the sign,
// counts as if it stood beside it, 0.59 em. TeX has none of this room. The page's style gives the three lengths to Chrome alone.
const (
	afterRoot     = "margin-inline-end:var(--after-root)"
	afterLowRoot  = "margin-inline-end:var(--after-low-root)"
	afterIntegral = "margin-inline-end:var(--after-integral)"
	integrals     = "∫∬∭∮∯∰"
)

// scriptRootStyle keeps the line of a root in a script off the fraction under it. The roots of TeX's font have the same few heights in a
// script as in the text, and TeX halves what is left over: the line stands 0.2 em over a fraction, a browser's 0.03 em (papers3/0563).
const scriptRootStyle = "msub > * + msqrt:has(mfrac) > *, msub > * + * msqrt:has(mfrac) > *, msup > * + msqrt:has(mfrac) > *, msup > * + * msqrt:has(mfrac) > *, " +
	"msubsup > * + msqrt:has(mfrac) > *, msubsup > * + * msqrt:has(mfrac) > * { padding-top: .17em !important; }"

// scriptBarStyle gives the bar over a letter of a script the whole pixel of gapOver, as the other narrow accents have it: the 0.03 em less that
// narrowGap has for a letter of the text let it touch a small j at some places between two pixels (papers5/1324).
const scriptBarStyle = "msub > * + mover > mo[style*='Accents Narrow'], msub > * + * mover > mo[style*='Accents Narrow'], " +
	"msup > * + mover > mo[style*='Accents Narrow'], msup > * + * mover > mo[style*='Accents Narrow'], " +
	"msubsup > * + mover > mo[style*='Accents Narrow'], msubsup > * + * mover > mo[style*='Accents Narrow'] { margin-bottom: 1px !important; }"

// SignRoomStyle gives a fraction TeX's room at its sides, \nulldelimiterspace (1.2 pt; a browser has one pixel). The others are the lengths, in
// em of the root and of the subscript. No other browser knows the property that is asked for. A root that is the subscript of an integral
// has one margin for both, its own the last: there the length for roots is the sum (papers3/0563), and what is in the root has the usual ones.
const SignRoomStyle = subscriptStyle + "\n" + scriptRootStyle + "\n" + scriptBarStyle + "\nmfrac:not([linethickness]) { padding-inline: .12em; }\n@supports (app-region: drag) { " +
	":root, [style*=\"--after-integral\"] > * { --after-root: -0.056em; --after-low-root: -0.223em; --after-integral: -0.84em; } :root { --over-root: 1; } " +
	"[style*=\"--after-integral\"] { --after-root: -0.896em; --after-low-root: -1.063em; } }"

// signRoom gives a root and the subscript of an integral in display style the style that takes the room away.
func signRoom(node *Node, display bool) {
	children := node.Elements()
	if len(children) == 0 {
		return
	}
	switch node.Name {
	case "msqrt", "mroot":
		style := afterRoot
		radicand := children
		if node.Name == "mroot" {
			radicand = children[:1]
		}
		height, depth := reachOf(radicand)
		if height+depth <= lowRoot {
			style = afterLowRoot
		}
		appendStyle(node, style)
		overRoot(radicand, height+depth)
	case "msub", "msubsup":
		if display && children[0].Name == "mo" && strings.Contains(integrals, tokenString(children[0])) && len(children) > 1 {
			appendStyle(children[1], afterIntegral)
		}
	}
}

// The smallest root is as high as the letters' size and has its line, 0.04 em, 0.05 em above what stands under it.
const (
	smallRoot = 1.0
	rootLine  = 0.094
	leastAir  = 0.06
)

// A browser rounds the height of letters to pixels, so that at one size the smallest root covers √j and at the next it does not, and the room
// behind it was wrong at one of them: the bracket stood on the j (papers/0051). From this height on a part of the depth is not counted; the
// sign is then the smallest at every size, as in print.
const (
	surelyLow = 0.84
	trimDepth = "margin-bottom:calc(-0.14em*var(--over-root))"
)

// overRoot gives what stands under a root the air TeX leaves over it. TeX shares the height the sign has too much between the top and
// the foot; Chrome leaves all of it at the foot, and rounds the height of letters down to a pixel, so that the line of the root touched
// them and the sign of √s hung under the line. Other browsers do as TeX does and do not know the length.
func overRoot(radicand []*Node, height float64) {
	air := max((smallRoot-rootLine-height)/2, leastAir)
	for _, node := range radicand {
		if node.Name != "mspace" {
			appendStyle(node, fmt.Sprintf("padding-top:calc(%.2fem*var(--over-root))", air))
			if height > surelyLow && height <= lowRoot {
				appendStyle(node, trimDepth)
			}
		}
	}
}

// lowRoot is the height, with the depth, up to which the smallest root covers what stands under it, in em; tallReach is that of anything that
// needs a larger one.
const (
	lowRoot   = 0.95
	tallReach = 2.0
)

// reachOf is how far a row reaches over its line and under it, in em, by the kind of its letters.
func reachOf(row []*Node) (height, depth float64) {
	for _, node := range row {
		up, down := reach(node)
		height, depth = max(height, up), max(depth, down)
	}
	return height, depth
}

func reach(node *Node) (height, depth float64) {
	children := node.Elements()
	switch node.Name {
	case "mi", "mn", "mtext":
		return letterReach(tokenString(node))
	case "mo":
		if strings.ContainsAny(tokenString(node), "()[]{}|/∣‖⟨⟩") {
			return tallReach, 0
		}
		if strings.ContainsAny(tokenString(node), ",;") {
			return 0.45, 0.2
		}
		return 0.6, 0.1
	case "mspace":
		return 0, 0
	case "mrow", "mstyle":
		return reachOf(children)
	case "msub", "msup":
		if len(children) != 2 {
			return tallReach, 0
		}
		height, depth = reach(children[0])
		_, down := reach(children[1])
		if node.Name == "msub" {
			return height, max(depth, 0.15+float64(1.3*down))
		}
		return max(height, 0.83), depth
	}
	return tallReach, 0
}

// letterReach is that of a word: letters with an ascender, digits and capitals are 0.7 em high, the others 0.45.
func letterReach(word string) (height, depth float64) {
	height = 0.45
	for _, letter := range norm.NFKC.String(strings.TrimSpace(word)) {
		if !strings.ContainsRune("acegmnopqrsuvwxyzαγεηικμνοπρςστυφχψωϵϕ", letter) {
			height = 0.7
		}
		if strings.ContainsRune(deepLetters, letter) {
			depth = 0.2
		}
	}
	return height, depth
}
