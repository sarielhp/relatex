package paperdoc

import (
	"fmt"
	"slices"
)

// codeChildTypes are what a listing holds: its lines, and the floats a page break set between them.
var codeChildTypes = []string{"paragraph", "figure_float", "table_float", "float_caption"}

// reportForeignInCode says how many blocks of another kind the reading left inside listings. Every output keeps them
// where they are printed: a fault in one listing must not cost the reader the whole document (books/0001).
func (b *builder) reportForeignInCode() {
	foreign := 0
	for _, node := range b.nodes {
		if node.Type != "code" {
			continue
		}
		for _, child := range node.Children {
			if !slices.Contains(codeChildTypes, b.nodes[child].Type) {
				foreign++
			}
		}
	}
	if foreign > 0 {
		b.diagnostics.Add("code.foreign_block", fmt.Sprintf("%d blocks that are no lines of code stand inside listings; "+
			"they are kept between the lines where they are printed", foreign), int64(foreign))
	}
}
