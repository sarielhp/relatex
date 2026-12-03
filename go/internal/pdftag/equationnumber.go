package pdftag

import "slices"

// equationNumberLeaf is the leaf a numbered display's number takes when the owners give its glyphs to
// the display itself: the display's last formula, which TeX sets beside the number. The display is no
// leaf (the model's tree holds only its formulas) and the number is no text of the model, so the
// owners left the glyphs open and the alignment bound "(13)" to the next paragraph's own "(13)"
// reference, which read back before the paragraph's first word (papers4 0943, 0966, papers5 1350). ""
// when node is no display or holds no formula leaf.
func (b *builder) equationNumberLeaf(node string) string {
	n, ok := b.doc.Nodes[node]
	if !ok || n.Type != "display_math" {
		return ""
	}
	for _, item := range slices.Backward(n.Content) {
		if item.Type == "math" {
			if _, isLeaf := b.leaves[item.Node]; isLeaf {
				return item.Node
			}
		}
	}
	return ""
}
