package mathexport

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// TeX sets \mbox{F} in S_{\mbox{F}} as large as the text of the paper, and \text{F} of amsmath as small as any subscript. The
// browser makes both small (papers4/0996). The box keeps the width TeX gave it: where the letters fill it at full size only, the
// page shows them so.

// printedSize marks the row that gives a text in a script the size it is printed in: that of the text of the page, or, for \mbox{\tiny TT}
// (papers6/1110), that of a script of a script.
const printedSize = "printed-size"

// The width of a box in parts of that of its letters in the text's size: seven tenths in a script, up to 0.86 for the wide letters of
// Times in small print. At full size it is one, a little less in a narrow font or in a caption of smaller print. The height of a box with
// a tall letter in it tells the two apart besides (papers6/0689, papers6/0886).
const (
	leastFull  = 0.89
	mostFull   = 1.2
	leastTall  = 0.86
	tallHeight = 0.69
	tinyShare  = 0.55
	lowerT     = 0.61
	tall       = "ABCDEFGHIJKLMNOPQRSTUVWXYZbdfhklÆŒ"
)

// romanWidths are the widths of the letters of Computer Modern Roman and of the blackboard letters of msbm (\mbox{\F Q} in papers2/0286), in
// thousandths of the size.
var romanWidths = func() map[rune]int {
	widths := map[rune]int{}
	for width, letters := range map[int]string{667: "𝔹𝔼𝕃𝕋ℤ", 944: "𝕄", 1000: "𝕎", 278: "il,.;:", 306: "fj", 333: " -", 361: "I", 389: "t()𝕀", 392: "r", 394: "s", 444: "cez", 500: "ago0123456789/𝕁",
		514: "J", 528: "kqvxy", 556: "bdhnpuS𝕊", 611: "Z𝔽ℙ", 625: "L", 653: "F", 681: "EP", 708: "B", 722: "wCT𝔸ℂ𝔻ℕℝ𝕌𝕍𝕏𝕐", 736: "R", 750: "AHNUVXY", 764: "D",
		778: "KOQ𝔾ℍ𝕂𝕆ℚ", 785: "G", 833: "m", 917: "M", 1028: "W"} {
		for _, letter := range letters {
			widths[letter] = width
		}
	}
	return widths
}()

// romanWidth is the width of a text in the size of its letters, 0 where one of them has no known width.
func romanWidth(text string) float64 {
	width := 0
	for _, letter := range text {
		if romanWidths[letter] == 0 {
			return 0
		}
		width += romanWidths[letter]
	}
	return float64(width) / 1000
}

// fullTexts sets the texts of scripts that TeX printed in the size of the page's text, or in that of a script of a script, in that size.
func fullTexts(root *Node) {
	for _, node := range append([]*Node{root}, root.Descendants()...) {
		if !slices.Contains(speechScripts, node.Name) {
			continue
		}
		for _, script := range node.Elements()[min(1, len(node.Elements())):] {
			tinyTexts(script)
			if text := onlyText(script); text != nil && !text.isTiny() {
				width, height := boxAround(script, text)
				fullText(text, width, height)
			}
		}
	}
}

// onlyText is the text that is all of a script beside empty struts; nil for any other script.
func onlyText(script *Node) *Node {
	var text *Node
	for _, node := range append([]*Node{script}, script.Descendants()...) {
		switch node.Name {
		case "mrow", "mpadded", "mspace":
		case "mtext":
			if text != nil {
				return nil
			}
			text = node
		default:
			return nil
		}
	}
	return text
}

// boxAround is the size of the smallest box of a script around its text that has a width, in em of the page; 0 for none. The space before
// the text, as of \text{ NLO}, or behind it, as of the comma between two marks of an author (papers6/0702), is none of its letters.
func boxAround(script, text *Node) (width, height float64) {
	space := 0.0
	for box := text.Parent; box != nil && box != script.Parent; box = box.Parent {
		if width, ok := pointValue(box, "width"); ok && box.Name == "mpadded" && width > 0 {
			return (width-space)/pageRootPoints - roomBehind(text), length(box, "height") / pageRootPoints
		}
		space += length(box, "lspace")
	}
	return 0, 0
}

// boxedText says whether a text is alone in its box, in upright letters.
func boxedText(text *Node) bool {
	box := text.Parent
	return box != nil && box.Name == "mpadded" && len(box.Elements()) == 1 &&
		!slices.ContainsFunc(strings.Fields(text.Get("class")), func(class string) bool { return !slices.Contains(uprightClasses, class) })
}

// uprightClasses are the classes of words in an upright face of medium weight.
var uprightClasses = []string{mathml.SansClass, mathml.SansWordsClass, mathml.SerifWordsClass}

// scriptDepth is how many scripts a node stands in, one within the other.
func scriptDepth(node *Node) int {
	depth := 0
	for ; node.Parent != nil; node = node.Parent {
		if slices.Contains(speechScripts, node.Parent.Name) && node.Parent.Elements()[0] != node {
			depth++
		}
	}
	return depth
}

// tinyTexts sets the texts of a script that are printed as small as a script of a script in that size: the tall letters of their boxes are.
// The browser sets a script of a script as small as TeX by itself, and one in that smaller still (papers6/0721).
func tinyTexts(script *Node) {
	for _, text := range script.Descendants() {
		if text.Name != "mtext" || !boxedText(text) || scriptDepth(text) != 1 {
			continue
		}
		letters, highest := tokenString(text), 0.0
		switch {
		case strings.ContainsAny(letters, tall):
			highest = tallHeight
		case strings.Contains(letters, "t"):
			highest = lowerT
		}
		if _, height := boxAround(script, text); height > 0 && height < tinyShare*highest {
			sizeText(text, "2")
		}
	}
}

// isTiny says whether tinyTexts has set the size of a text.
func (text *Node) isTiny() bool { return text.Parent.Get("class") == printedSize }

func fullText(text *Node, width, height float64) {
	letters := strings.TrimSpace(tokenString(text))
	if !boxedText(text) {
		return
	}
	natural := romanWidth(letters)
	if natural == 0 || width < leastFull*natural || width > mostFull*natural {
		return
	}
	if height > 0 && height < leastTall*tallHeight && strings.ContainsAny(letters, tall) {
		return
	}
	sizeText(text, "0")
}

// sizeText sets a text in the size of a level of scripts.
func sizeText(text *Node, level string) {
	box := text.Parent
	row := &Node{Name: "mstyle", Parent: box}
	row.SetAttribute("class", printedSize)
	row.SetAttribute("scriptlevel", level)
	row.setElements([]*Node{text})
	box.setElements([]*Node{row})
}
