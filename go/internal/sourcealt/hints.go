package sourcealt

import (
	"sort"

	"github.com/sarielhp/relatex/internal/authorhints"
)

// DocNode is the minimal typed node view needed by ApplyHintsTyped.
type DocNode struct {
	Type     string
	Children []string
	Images   int
}

// ImageRef identifies one image span inside a document node by node id and content index.
type ImageRef struct {
	NodeID     string
	ImageIndex int
}

// HintAssignment is one alt-text assignment resolved from author hints onto an image.
type HintAssignment struct {
	Ref  ImageRef
	Text string
}

// ResolveHints computes the ordered list of image alt assignments from author hints on a typed node tree.
func ResolveHints(root string, nodes map[string]DocNode, labels map[string]string, hints *authorhints.Hints) []HintAssignment {
	if hints == nil {
		return nil
	}
	alt := hints.Sections["alt"]
	if len(alt) == 0 {
		return nil
	}
	figures := typedFigureOwners(nodes, root)
	keys := make([]string, 0, len(alt))
	for key := range alt {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var out []HintAssignment
	for _, key := range keys {
		text := Normalize(alt[key].Value)
		if text == "" || Placeholder(text) {
			continue
		}
		figure, ok := figures[labels[key]]
		if !ok {
			continue
		}
		for _, ref := range typedFigureImages(nodes, figure) {
			out = append(out, HintAssignment{Ref: ref, Text: text})
		}
	}
	return out
}

func typedFigureOwners(nodes map[string]DocNode, root string) map[string]string {
	owners := map[string]string{}
	var walk func(string, string)
	walk = func(id, figure string) {
		node, ok := nodes[id]
		if !ok {
			return
		}
		if node.Type == "figure_float" {
			figure = id
		}
		if figure != "" {
			owners[id] = figure
		}
		for _, child := range node.Children {
			walk(child, figure)
		}
	}
	walk(root, "")
	for id, node := range nodes {
		if node.Type == "figure_float" {
			if _, known := owners[id]; !known {
				walk(id, "")
			}
		}
	}
	return owners
}

func typedFigureImages(nodes map[string]DocNode, figure string) []ImageRef {
	var images []ImageRef
	var walk func(string)
	walk = func(id string) {
		node, ok := nodes[id]
		if !ok {
			return
		}
		for i := range node.Images {
			images = append(images, ImageRef{NodeID: id, ImageIndex: i})
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(figure)
	return images
}
