package mathexport

import "slices"

// scriptedFence puts a delimiter of a given size that carries a script in a row of its own, as the ) of \biggr)^2 is where LaTeX sets \big
// and its larger forms as one sign (with \DocumentMetadata). Chrome gives a delimiter its size in a row only: as the base of a script it was
// as small as the letters (books/0008).
func scriptedFence(node *Node) {
	if !slices.Contains([]string{"msub", "msup", "msubsup"}, node.Name) {
		return
	}
	base := node.Elements()[0]
	if base.Name == "mo" && base.Has("minsize") {
		wrap(node, base, base)
	}
}
