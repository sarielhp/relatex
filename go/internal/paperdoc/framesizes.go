package paperdoc

import "github.com/sarielhp/relatex/internal/mathml"

// The printed sizes of the framed boxes in formulas (mathml.ReadFrameSizes), kept beside the MathML by path, as the rooms of the
// rows of arrays are.

func (node *Node) readFrameSizes(f *fields) {
	list, ok := f.rest["frame_sizes"].([]any)
	if !ok {
		return
	}
	frames := make([]mathml.FrameSize, 0, len(list))
	for _, value := range list {
		g := newFields(asMap(value))
		path, size := g.str("path"), take[int64](g, "size_sp")
		if size == nil || len(g.rest) != 0 {
			return
		}
		frame := mathml.FrameSize{Path: path, SizeSP: *size}
		frames = append(frames, frame)
	}
	node.FrameSizes = frames
	delete(f.rest, "frame_sizes")
}

func frameSizeList(frames []mathml.FrameSize) []any {
	list := make([]any, len(frames))
	for index, frame := range frames {
		list[index] = map[string]any{"path": frame.Path, "size_sp": frame.SizeSP}
	}
	return list
}

// checkFrameSizes: each size is that of another box of the formula, in document order.
func checkFrameSizes(node *Node, math *mathml.Node) {
	if node.FrameSizes == nil {
		return
	}
	next := 0
	mathml.VisitPaths(math, func(element *mathml.Node) string { return element.Name }, func(element *mathml.Node, path string) {
		if next < len(node.FrameSizes) && node.FrameSizes[next].Path == path && element.Name == "mpadded" && node.FrameSizes[next].SizeSP > 0 {
			next++
		}
	})
	if next == 0 || next != len(node.FrameSizes) {
		fail("Invalid sizes of a formula's framed boxes")
	}
}
