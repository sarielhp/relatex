package mathexport

import (
	"slices"
	"strconv"
	"strings"
)

// TeX has two sizes of scripts: the script of a script of a script is as large as that of a script. A browser makes each smaller than
// the one before, the third 0.36 of the text where TeX prints 0.5. The page keeps the third and all further ones at the second size.

// deepestScript is the last level of scripts with a size of its own, scriptSize the style of all beyond it.
const (
	deepestScript = 2
	scriptSize    = "math-depth:2"
)

// limitScripts gives every element that would be beyond the last size the last one, and signs their room (signRoom). level and display are what the parent gives.
func limitScripts(node *Node, level int, display bool) {
	if own, ok := node.RawAttribute("displaystyle"); ok {
		display = own == "true"
	} else if node.Name == "mtable" {
		display = false // so says the browser's own style sheet: a fraction in a cell is a small one
	}
	if own, ok := node.RawAttribute("scriptlevel"); ok {
		value, err := strconv.Atoi(own)
		if err != nil {
			return
		}
		if strings.HasPrefix(own, "+") || strings.HasPrefix(own, "-") {
			value += level
		}
		level = max(value, 0)
	}
	if level > deepestScript {
		appendStyle(node, scriptSize)
		level = deepestScript
	}
	signRoom(node, display)
	style := Style{"displaystyle": strconv.FormatBool(display)}
	for index, child := range node.Elements() {
		if index == 0 && slices.Contains(scriptParents, node.Name) {
			limitScripts(child, level, display)
		} else if deeper, ok := (&Presentation{}).scriptIncrement(node, style, index); ok {
			limitScripts(child, level+deeper, false)
		} else {
			limitScripts(child, level, display)
		}
	}
}
