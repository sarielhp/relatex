package mathexport

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// fenceHeight is the attribute with the height of a delimiter of \left, \middle or \right as TeX printed it, from its top to its foot, in
// ems of the size it stands in (tex/relatex-math-fences.lua).
const fenceHeight = "data-relatex-height"

// fenceSizes are the delimiters of the page's formula font (Latin Modern Math), each size with its height and width in ems; one taller
// than the last is set from pieces and has the last width. lib/relatex/math_fence_room.rb has the same table.
var fenceSizes = []struct {
	signs string
	sizes [][2]float64
}{
	{"()", [][2]float64{{.996, .389}, {1.094, .422}, {1.194, .458}, {1.444, .523}, {1.792, .597}, {2.092, .663}, {2.392, .736}, {2.990, .875}}},
	{"[]", [][2]float64{{1, .278}, {1.1, .340}, {1.2, .417}, {1.45, .444}, {1.8, .472}, {2.1, .499}, {2.4, .528}, {3, .667}}},
	{"{}", [][2]float64{{1, .5}, {1.1, .540}, {1.2, .583}, {1.45, .624}, {1.8, .667}, {2.1, .707}, {2.4, .750}, {3, .902}}},
	{"|∣", [][2]float64{{1, .278}, {1.202, .278}, {1.444, .278}, {1.734, .278}, {2.084, .278}, {2.502, .278}, {3.004, .278}, {3.606, .278}}},
	{"∥", [][2]float64{{1, .5}, {1.202, .354}, {1.444, .364}, {1.734, .372}, {2.084, .386}, {2.502, .396}, {3.004, .410}, {3.606, .424}}},
	{"‖", [][2]float64{{1, .398}, {1.202, .354}, {1.444, .364}, {1.734, .372}, {2.084, .386}, {2.502, .396}, {3.004, .410}, {3.606, .424}}},
	{"⟨⟩", [][2]float64{{1, .389}, {1.1, .428}, {1.2, .472}, {1.45, .537}, {1.8, .611}, {2.1, .677}, {2.4, .750}, {3, .908}}},
	{"⌊⌋⌈⌉", [][2]float64{{1, .444}, {1.1, .458}, {1.2, .472}, {1.45, .499}, {1.8, .528}, {2.1, .555}, {2.4, .583}, {3, .623}, {3.05, .667}}},
	{`/\`, [][2]float64{{1, .5}, {1.31, .617}, {1.716, .768}, {2.248, .964}, {2.944, 1.222}, {3.858, 1.557}, {5.054, 1.997}, {6.62, 2.572}}},
	{"⟮⟯", [][2]float64{{1.024, .287}, {1.126, .305}, {1.228, .323}, {1.482, .370}, {1.836, .432}, {2.14, .485}, {2.444, .541}, {3.052, .647}}},
}

// closeHeight is how much shorter than printed a size of the page's font may be: the fonts' sizes differ by that little.
const closeHeight = .05

// belowSize is how much less than a size of the font is asked for, for a browser takes the next larger one when it is a hair too small.
const belowSize = .01

// fenceRoom gives a delimiter the size it was printed with, and the width of that size. One that TeX set at a given size (\big where LaTeX sets
// it as one sign, decision 273) has it whatever is beside it, and also when the table does not have the sign (an arrow). Chrome reserves the width of the largest one its
// font has: round brackets around one line of text stood 0.2 em too far from what is between them (papers3/0817). It also chooses the
// size by what is between them, and the letters of the page are not as high as the printed ones. The width is that of the page's font, not of
// the paper's, whose brackets may be narrower (newtxmath). Around a table, whose rows may stand wider apart on the page, the printed size is the least.
func fenceRoom(node *Node) {
	printed, ok := node.RawAttribute(fenceHeight)
	if !ok {
		return
	}
	node.RemoveAttribute(fenceHeight)
	height, err := strconv.ParseFloat(printed, 64)
	sign := []rune(strings.Join(node.Texts(), ""))
	if err != nil || len(sign) != 1 || node.Get("stretchy") == "false" {
		return
	}
	given := node.Has("minsize")
	if given {
		node.SetAttribute("minsize", fmt.Sprintf("%.3fem", height))
		node.RemoveAttribute("maxsize")
	}
	for _, font := range fenceSizes {
		if strings.ContainsRune(font.signs, sign[0]) {
			sizeFence(node, font.sizes, height)
		}
	}
	if given && node.Get("stretchy") != "false" {
		node.SetAttribute("stretchy", "true")
		node.SetAttribute("maxsize", node.Get("minsize"))
	}
}

func sizeFence(node *Node, sizes [][2]float64, height float64) {
	at := slices.IndexFunc(sizes, func(size [2]float64) bool { return size[0] >= height-closeHeight })
	width := sizes[len(sizes)-1][1]
	switch {
	case at == 0:
		node.SetAttribute("stretchy", "false")
		node.RemoveAttribute("minsize")
		return
	case at > 0:
		height, width = sizes[at][0]-belowSize, sizes[at][1]
	}
	node.SetAttribute("stretchy", "true")
	size := fmt.Sprintf("%.3fem", height)
	node.SetAttribute("minsize", size)
	if node.Parent == nil || !slices.ContainsFunc(node.Parent.Descendants(), func(inside *Node) bool { return inside.Name == "mtable" }) {
		node.SetAttribute("maxsize", size)
	}
	appendStyle(node, fmt.Sprintf("width:%.3fem", width))
}
