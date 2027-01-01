package mathexport

// lineDrop is how far below another box, in points, a box is at least when it is the next line and not a lowered letter beside it (TeX).
const lineDrop = 4.0

// startsLine reports whether a box begins a line under the box before it, as the lines of a \parbox in a formula do. TeX prints
// nothing between the last word of a line and the first of the next, so their text needs a space there.
func startsLine(before, box *Node) bool {
	for _, part := range []*Node{before, box} {
		if part.Name != "mpadded" || !part.Has("voffset") {
			return false
		}
	}
	return length(before, "voffset")-length(box, "voffset") > lineDrop
}
