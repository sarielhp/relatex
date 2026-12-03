package reviewpage

import (
	"path/filepath"
	"slices"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// floatIndex answers, for a block of the export's document, which figure float holds it.
type floatIndex struct {
	types   map[string]string // node id to its type
	parents map[string]string // node id to its parent's id
}

func newFloatIndex(doc map[string]any) *floatIndex {
	index := &floatIndex{types: map[string]string{}, parents: map[string]string{}}
	nodes, _ := doc["nodes"].(map[string]any)
	for id, raw := range nodes {
		node, _ := raw.(map[string]any)
		index.types[id] = text(node["type"])
		children, _ := node["children"].([]any)
		for _, child := range children {
			if name, ok := child.(string); ok {
				index.parents[name] = id
			}
		}
	}
	return index
}

// floatOf is the innermost figure float holding the block, "" when the block is in none (or is not a node).
func (x *floatIndex) floatOf(block string) string {
	for steps := 0; block != "" && steps < 1000; steps++ {
		if x.types[block] == "figure_float" {
			return block
		}
		block = x.parents[block]
	}
	return ""
}

// captionImages are the figure files of the float a caption belongs to, found exactly: the report item names the
// caption's block, the block's innermost figure float is looked up in the document, and the figures are those with
// a place in that float (an outer caption also shows the pictures of its sub-floats). Nothing is matched by text:
// the report's caption text drops the math the document keeps. When no figure file is found, why says so for the card.
func captionImages(paper Paper, index *floatIndex, figures []*figdesc.Figure, item map[string]any) (files []string, why string) {
	block := text(item["block"])
	switch {
	case paper.Doc == nil || index == nil:
		return nil, "No export of this item was found, so its figure cannot be shown."
	case block == "":
		return nil, "The accessibility report names no caption block for this item, so its figure cannot be found."
	}
	float := index.floatOf(block)
	if float == "" {
		return nil, "This caption is not inside a figure float of the document (it belongs to a " + text(item["float"]) +
			"), so it has no figure file to show."
	}
	for _, figure := range figures {
		if slices.Contains(figure.Floats, float) {
			files = append(files, filepath.Join(paper.Output, filepath.FromSlash(figure.File)))
		}
	}
	if len(files) == 0 {
		return nil, "The caption's float holds no figure file the export lists (a drawing built in place, or a table)."
	}
	return files, ""
}
