package mathexport

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// TeX lowers the subscript of a letter by a length of the font, whatever the letter. A browser lowers it from the lower end of the
// letter too: the k of f_k stood 0.41 em under the line, that of x_k 0.25 em. The page takes the part under the line from the height
// of such a letter; its ink stays.

// deepLetters are the letters that reach under the line in TeX's italic, without the styles of the mathematical alphabets.
const deepLetters = "fgjpqyQβγζημξρςφχψ"

// deepStyled are the letters of the script and Fraktur alphabets that do so and whose plain form does not.
const deepStyled = "𝒢𝒥𝒴𝓖𝓙𝓨𝔉𝔍𝔓𝔜𝔥𝔵𝔷𝕱𝕳𝕵𝕻𝖄𝖅𝖍𝖝𝖟ℌℨ"

// letterDepth removes a deep letter's depth; baseScriptDepth removes the extra SubscriptBaselineDropMin on nested subscripts
// (papers3/0790); subExponentRoom and narrowAccentRoom remove excess top room on exponents and narrow accents in subscripts (papers3/0853).
const (
	letterDepth      = "margin-bottom:-0.25em"
	baseScriptDepth  = "margin-bottom:-0.20em"
	subExponentRoom  = "margin-top:-0.22em"
	narrowAccentRoom = "margin-top:-0.25em"
	accentedSubRoom  = "padding-top:0.15em"
)

// subscriptStyle is for every other base. TeX lowers the subscript of a word, a bracketed part or a fraction from its lower end by 0.035 em
// (sub_drop of the script's font), and a browser by the 0.2 em of the page's font: the 10 of log_10 stood 0.45 em under the line, printed
// 0.24 (papers3/0632). The page takes the difference from the lower end of the base; a style of its own goes before it.
const subscriptStyle = "msub > :first-child, msubsup > :first-child, mmultiscripts > :first-child { margin-bottom: -.165em; }"

// levelSubscript gives the base of a subscript its style when it is one deep letter, an accent over it or none, or a deep letter with an
// exponent: TeX sets the subscript of j^α{}_β beside an empty box.
func levelSubscript(node *Node) {
	if node.Name != "msub" && node.Name != "msubsup" {
		return
	}
	elements := node.Elements()
	if len(elements) == 0 {
		return
	}
	base := elements[0]
	for (base.Name == "mover" || base.Name == "msup") && len(base.Elements()) > 0 {
		base = base.Elements()[0]
	}
	if base.Name != "mi" {
		return
	}
	text := strings.Join(base.Texts(), "")
	letter := []rune(norm.NFKC.String(text))
	if len(letter) == 1 && (strings.ContainsRune(deepLetters, letter[0]) || strings.Contains(deepStyled, text)) && !strings.Contains(base.Get("style"), letterDepth) {
		appendStyle(base, letterDepth)
	}
}

func baseIsSubscript(base *Node) bool {
	for base != nil && base.Name != "msub" && base.Name != "msubsup" {
		children := base.Elements()
		if len(children) == 0 || (base.Name != "mover" && base.Name != "msup" && ((base.Name != "mrow" && base.Name != "mstyle") || len(children) != 1)) {
			return false
		}
		base = children[0]
	}
	return base != nil
}

// levelJoinedSubscripts levels subscripts after speech cleaning has joined empty-base subscripts and styled superscript accents.
func levelJoinedSubscripts(root *Node) {
	for _, node := range append([]*Node{root}, root.Descendants()...) {
		levelSubscript(node)
		if elements := node.Elements(); (node.Name == "msub" || node.Name == "msubsup") && len(elements) > 1 {
			if baseIsSubscript(elements[0]) && !strings.Contains(elements[0].Get("style"), "margin-bottom:") {
				appendStyle(elements[0], baseScriptDepth)
			}
			trimSubscriptTop(elements[1], node.Name == "msubsup")
		}
	}
}

// wideAccentRoom is the empty part over the ink of a wide accent in the box a browser gives it, in em of a script. A browser lowers a
// subscript until the top of its box is under the letters' middle: the W of Q_{\widetilde{W}} stood 0.65 em under the line, printed 0.36
// (papers6/0788).
var wideAccentRoom = map[string]string{"~": "margin-top:-0.44em", "^": "margin-top:-0.26em"}

// levelAccents takes that part from the wide accents of a subscript.
func levelAccents(node *Node) {
	if elements := node.Elements(); (node.Name == "msub" || node.Name == "msubsup") && len(elements) > 1 {
		for _, over := range append([]*Node{elements[1]}, elements[1].Descendants()...) {
			parts := over.Elements()
			if over.Name != "mover" || len(parts) != 2 || parts[1].Get("stretchy") != "true" {
				continue
			}
			if room := wideAccentRoom[strings.TrimSpace(tokenString(parts[1]))]; room != "" && !strings.Contains(parts[1].Get("style"), room) {
				appendStyle(parts[1], room)
			}
		}
	}
}

// trimSubscriptTop trims excess top height of exponents and accents in a subscript, stopping before roofs and fraction bars. Under a
// superscript an accented letter with an exponent, which leaves out its accent, keeps the room of the exponent, or the accent touches
// the superscript (the dot of the norm in \dot B^s to the p, papers2/0338).
func trimSubscriptTop(node *Node, under bool) {
	switch node.Name {
	case "msqrt", "mroot", "mtable", "mfrac":
		return
	case "mover", "munderover":
		if parts := node.Elements(); len(parts) >= 2 {
			trimSubscriptAccent(parts[len(parts)-1])
		}
		return
	case "msup", "msubsup":
		trimSubscriptExponent(node, under && node.Elements()[0].Name == "mover")
	}
	for _, child := range node.Elements() {
		trimSubscriptTop(child, under)
	}
}

// trimSubscriptExponent does so for a part with an exponent. Accented is whether it is an accented letter under a superscript.
func trimSubscriptExponent(node *Node, accented bool) {
	switch {
	case strings.Contains(node.Get("style"), "margin-top:"):
	case !accented:
		appendStyle(node, subExponentRoom)
	case node.Name == "msubsup":
		appendStyle(node, accentedSubRoom)
	}
}

func trimSubscriptAccent(over *Node) {
	if over.Name != "mo" || strings.Contains(over.Get("style"), "margin-top:") {
		return
	}
	room := ""
	if over.Get("stretchy") == "true" {
		room = wideAccentRoom[strings.TrimSpace(tokenString(over))]
	} else if over.Get("stretchy") == "false" && strings.Contains(over.Get("style"), NarrowFamily) {
		room = narrowAccentRoom
	}
	if room != "" {
		appendStyle(over, room)
	}
}
