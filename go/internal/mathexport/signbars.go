package mathexport

import (
	"slices"
	"strings"
)

// A bar over or under an integral or another large sign (\underline{\int_a^b}, the lower Darboux integral) stands as near as one over a letter
// in TeX. A browser takes it for a limit of the sign and leaves 0.63 em between them (books/0005): its margin takes most of that back.
const barAtSignGap = "-0.45em"

// barAtSign reports whether a mark is a bar at a large sign, alone or with its limits.
func barAtSign(node *Node, mark string) bool {
	if mark != "_" && mark != "‾" {
		return false
	}
	base := node.Element(1)
	for base != nil && base.Name != "mo" {
		alone := slices.Contains([]string{"mrow", "mstyle", "mpadded"}, base.Name) && len(base.Elements()) == 1
		if !alone && !slices.Contains(scripted, base.Name) {
			return false
		}
		base = base.Element(1)
	}
	return base != nil && len([]rune(tokenString(base))) == 1 && strings.Contains(largeOperators, tokenString(base))
}
