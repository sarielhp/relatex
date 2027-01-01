package mathexport

import "github.com/sarielhp/relatex/internal/mathml"

// SetFrameSizes enlarges the framed boxes of a formula that TeX printed in small print as much as the page enlarges their letters,
// which it shows at the size of the text: FitToPage took their lengths for those of body text. It runs after FitToPage, with its base.
func SetFrameSizes(root *Node, frames []mathml.FrameSize, base int64) {
	if len(frames) == 0 || base <= 0 {
		return
	}
	sizes := map[string]int64{}
	for _, frame := range frames {
		sizes[frame.Path] = frame.SizeSP
	}
	eachPath(root, func(box *Node, path string) {
		size := sizes[path]
		if size <= 0 {
			return
		}
		box.smallPrint = true
		factor := float64(base) / float64(size)
		for _, node := range append([]*Node{box}, box.Descendants()...) {
			for _, name := range lengthAttributes[node.Name] {
				scalePoints(node, name, factor)
			}
		}
	})
}

// fitWidth is the style of a box, or a piece, that is as wide as what the browser draws in it, however wide TeX's was.
const fitWidth = "width:max-content"

// closeUp lets a framed box of small print end after its signs: small letters are wider for their size than those of the text, so
// TeX's width enlarged leaves room at the right. The distance inside the left bar is kept inside the right one. It reads the pieces
// after flow has set their widths.
func (line linePieces) closeUp() {
	bar := func(piece *Node) bool {
		offset, _ := pointValue(piece, "voffset")
		return isUpright(piece, offset)
	}
	last := len(line.pieces) - 1
	if bar(line.pieces[last]) {
		last--
	}
	if last < 0 || !fits(line.pieces[last], line.distances[last]) {
		return
	}
	inset := 0.0
	if last > 0 && bar(line.pieces[0]) {
		inset = max(line.distances[0]-length(onlyLine(line.pieces[0]), "width"), 0)
	}
	appendStyle(line.box, fitWidth)
	appendStyle(line.pieces[last], fitWidth+";padding-inline-end:"+pointText(inset))
}
