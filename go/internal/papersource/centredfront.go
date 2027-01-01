package papersource

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// REVTeX centres the authors and their affiliations with glue of a limited stretch instead of \centering, so TeX's skips call the lines plain
// (papers4/1074). Their places tell it: each line of the block stands in the middle of the page, under a title that TeX centred there.

const (
	// onMiddle is how far the middle of a centred line may be from the middle of the title, in bp.
	onMiddle = 1.0
	// strayMiddle is how far it may be when both edges of the lines step by clearStep or more: a space the author left before a word or a \\
	// moves a centred line by half of it (papers2/0240, papers4/1038, papers2/0481).
	strayMiddle = 6.0
	clearStep   = 15.0 // more than the indent of a paragraph, 14.94 at 10pt
	// strayLine is how far that of a single line between two centred paragraphs may be, for the same reason (papers5/1407).
	strayLine = 3.0
	// raggedLines is the least difference between the widths of the lines of a centred block that may fill the text, in bp: those of a full
	// paragraph are equal.
	raggedLines = 4.0
	// loneLine is the largest share of the text's width that lines take which cannot be full ones; a longer one may be a full line (longLine).
	loneLine = 0.75
	// wideRoom is the share of the text's width that is left at the end of a line where it was told to end. Lines TeX breaks between words
	// may, with stretching glue at both sides, end a word early.
	wideRoom = 0.12
)

// centreUnderTitle centres the paragraphs that follow a centred one before the first section and stand in the middle under it. A line in the
// middle that may be a full one waits for the next paragraph: between two centred ones it is centred too (papers3/0786, an affiliation as wide
// as the abstract), also when a space at its end moves it a little.
func (r *lineReader) centreUnderTitle(document *paperdoc.Document) {
	root, width := document.Nodes[document.Root], docColumnWidthBP(document)
	if root == nil || width == 0 {
		return
	}
	axis, known := 0.0, false
	var waiting []string
	for _, id := range root.Children {
		node := document.Nodes[id]
		if node == nil || node.Type == "section" {
			return
		}
		lines := r.lines[id]
		if node.Type != "paragraph" || len(lines) == 0 || holdsTable(node) {
			known, waiting = false, nil
			continue
		}
		switch {
		case node.Align != nil:
			known = *node.Align == reading.Centred
			if place := middle(reading.Hull(lines)); known && math.Abs(place-axis) <= onMiddle {
				r.centreAll(document, waiting, width)
			}
			waiting, axis = nil, middle(reading.Hull(lines))
		case known && (allOnMiddle(lines, axis, width) || r.longLine(id, axis)):
			r.centreAll(document, append(waiting, id), width)
			waiting = nil
		case known && len(lines) == 1 && math.Abs(middle(lines[0])-axis) <= strayLine:
			waiting = append(waiting, id)
		default:
			known, waiting = false, nil
		}
	}
}

func (r *lineReader) centreAll(document *paperdoc.Document, ids []string, width float64) {
	for _, id := range ids {
		r.centre(document.Nodes[id], width)
	}
}

// centre centres a paragraph and ends its lines where they were told to end.
func (r *lineReader) centre(node *paperdoc.Node, width float64) {
	centred := reading.Centred
	node.Align = &centred
	printed, places := forcedBreaks(r.lines[node.ID], r.texts[node.ID], width*(1-wideRoom))
	breakAt(node, printed, places)
}

// longLine is whether a paragraph is one long line with its middle at the axis that ends where no line of a paragraph of several lines does:
// words fill their measure to the end, and the measure of an abstract, or of the text, has more lines than one (papers/0085, affiliations).
// The lines of a centred block, as a caption, tell no measure (papers/0020).
func (r *lineReader) longLine(id string, axis float64) bool {
	lines := r.lines[id]
	if len(lines) != 1 || math.Abs(middle(lines[0])-axis) > onMiddle {
		return false
	}
	for _, others := range r.lines {
		if len(others) > 1 && !allOnMiddle(others, middle(reading.Hull(others)), 0) && slices.ContainsFunc(others, func(line reading.Extent) bool {
			return math.Abs(line.Left-lines[0].Left) <= onMiddle && math.Abs(line.Right-lines[0].Right) <= onMiddle
		}) {
			return false
		}
	}
	return true
}

// allOnMiddle is whether every line has its middle at the axis, and the lines are not merely full ones.
func allOnMiddle(lines []reading.Extent, axis, width float64) bool {
	away, narrow, wide := 0.0, lines[0], lines[0]
	for _, line := range lines {
		away = max(away, math.Abs(middle(line)-axis))
		if line.Right-line.Left < narrow.Right-narrow.Left {
			narrow = line
		}
		if line.Right-line.Left > wide.Right-wide.Left {
			wide = line
		}
	}
	if away > onMiddle {
		return away <= strayMiddle && narrow.Left-wide.Left >= clearStep && wide.Right-narrow.Right >= clearStep
	}
	widest := wide.Right - wide.Left
	return widest <= loneLine*width || widest-(narrow.Right-narrow.Left) >= raggedLines
}
