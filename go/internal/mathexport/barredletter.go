package mathexport

import (
	"slices"
	"strings"
)

const (
	shortStroke = "\u0335"
	barredH     = "ℏ"
	macron      = "¯"
)

// joinBarredH writes an h under a short stroke set as an accent, as MnSymbol has its \hbar, as the one letter it is: a browser draws
// the stroke over the letter instead of through it (papers6/1008). It reports whether there was one.
func joinBarredH(root *Node) bool {
	found := joinLoweredBar(root)
	for _, node := range root.Descendants() {
		parts := node.Elements()
		if node.Name != "mover" || len(parts) != 2 || strings.TrimSpace(tokenString(parts[1])) != shortStroke {
			continue
		}
		if text := strings.TrimSpace(tokenString(parts[0])); text != "h" && text != "ℎ" {
			continue
		}
		letter := parts[0]
		letter.SetText(barredH)
		letter.SetAttribute("mathvariant", "normal")
		node.Name, node.Attrs = "mrow", nil
		node.setElements([]*Node{letter})
		found = true
	}
	return found
}

// joinLoweredBar writes an h behind a macron that is set lower and takes no room as the one letter it is, as mathptmx has its \hbar.
func joinLoweredBar(root *Node) bool {
	found := false
	for _, node := range append([]*Node{root}, root.Descendants()...) {
		parts := node.Elements()
		for at := 0; at+1 < len(parts); at++ {
			if !loweredBar(parts[at]) || !slices.Contains([]string{"h", "ℎ"}, strings.TrimSpace(tokenString(parts[at+1]))) {
				continue
			}
			parts[at+1].SetText(barredH)
			parts[at+1].SetAttribute("mathvariant", "normal")
			parts = slices.Delete(slices.Clone(parts), at, at+1)
			node.setElements(parts)
			found = true
		}
	}
	return found
}

// loweredBar is a box without a width that holds one macron, set lower than its line, and nothing else.
func loweredBar(box *Node) bool {
	if width, ok := pointValue(box, "width"); box.Name != "mpadded" || !ok || width != 0 {
		return false
	}
	var signs strings.Builder
	lowered := false
	for _, inner := range append([]*Node{box}, box.Descendants()...) {
		offset, _ := pointValue(inner, "voffset")
		lowered = lowered || offset < 0
		if len(inner.Elements()) == 0 {
			signs.WriteString(strings.TrimSpace(tokenString(inner)))
		}
	}
	return lowered && signs.String() == macron
}
