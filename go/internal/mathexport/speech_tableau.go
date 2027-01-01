package mathexport

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

// A Young tableau in a formula (ytableau) is one row of pinned pieces: each box prints what it holds and then its four lines, left,
// right, upper and lower. A speech engine passes over lines, so that a diagram was silent and a tableau was a row of numbers
// without its shape. The boxes give the name.

// thinLine is the greatest thickness of a line of a box, in points; a thicker piece is its colour.
const thinLine = 2.0

// tableauOrdinals name the rows; a number would run into the numbers in the boxes.
var tableauOrdinals = []string{"first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth",
	"eleventh", "twelfth"}

const (
	tableauPrefix = "_Young-tableau:prefix(_("
	tableauEnd    = ",_end-tableau))"
	// loneBox is a frame with nothing in it, the smallest diagram.
	loneBox = "box"
)

type tableauLine struct{ x, y, width, height float64 }

func (l tableauLine) upright() bool { return l.width <= thinLine && l.height > thinLine }
func (l tableauLine) across() bool  { return l.height <= thinLine && l.width > thinLine }

type tableauBox struct {
	x, y, side float64
	held       []*Node
	column     int
}

// nameTableaux names each tableau of a formula; next is the number of the last named box.
func nameTableaux(node *Node, next *int) {
	for _, child := range node.Elements() {
		nameTableaux(child, next)
	}
	if node.Name != "mrow" || node.Has("intent") {
		return
	}
	if rows := tableauRows(node); rows != nil {
		if intent := tableauIntent(rows, next); intent != "" {
			node.SetAttribute("intent", intent)
			if !strings.HasPrefix(intent, tableauPrefix) {
				holdName(node)
			}
		}
	}
}

// holdName puts a sign without width into a diagram: MathCAT drops a part that shows only lines, with its name, and then the names
// of the parts after it.
func holdName(row *Node) {
	pieces := row.Elements()
	holder := pieces[len(pieces)-1].Clone()
	sign := &Node{Name: "mtext", Parent: holder}
	sign.SetText("\u200b")
	holder.setElements([]*Node{sign})
	row.setElements(append(pieces, holder))
}

// tableauRows are the boxes of a row of pieces from the upper row down; nil when it holds anything but boxes in one grid.
func tableauRows(row *Node) [][]tableauBox {
	boxes := tableauBoxes(row)
	if len(boxes) == 0 || len(boxes) == 1 && len(boxes[0].held) > 0 {
		return nil
	}
	left, side := math.Inf(1), boxes[0].side
	for _, box := range boxes {
		left = math.Min(left, box.x)
	}
	slices.SortStableFunc(boxes, func(a, b tableauBox) int {
		if near(a.y, b.y) {
			return cmp.Compare(a.x, b.x)
		}
		return cmp.Compare(b.y, a.y)
	})
	var rows [][]tableauBox
	for index := range boxes {
		box := &boxes[index]
		column := math.Round(float64((box.x - left) / side))
		if !near(box.side, side) || math.Abs(box.x-left-float64(column*side)) > thinLine {
			return nil
		}
		box.column = int(column) + 1
		if index == 0 || !near(box.y, boxes[index-1].y) {
			rows = append(rows, nil)
		} else if box.column != boxes[index-1].column+1 {
			return nil
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], *box)
	}
	return rows
}

func tableauBoxes(row *Node) []tableauBox {
	var boxes []tableauBox
	var held []*Node
	var lines []tableauLine
	for _, piece := range row.Elements() {
		if !pinnedPiece(piece) {
			return nil
		}
		line, drawn := pinnedLine(piece)
		switch {
		case !drawn && len(lines) > 0:
			return nil
		case !drawn:
			if showsToken(piece) {
				held = append(held, piece)
			}
			continue
		case !line.upright() && !line.across():
			continue
		}
		if lines = append(lines, line); len(lines) < 4 {
			continue
		}
		if !closedBox(lines) {
			return nil
		}
		boxes = append(boxes, tableauBox{x: lines[0].x, y: lines[0].y, side: lines[1].x - lines[0].x, held: held})
		held, lines = nil, nil
	}
	if len(held)+len(lines) > 0 {
		return nil
	}
	return boxes
}

// closedBox is whether four lines are the left, right, upper and lower one of a box.
func closedBox(lines []tableauLine) bool {
	left, right, upper, lower := lines[0], lines[1], lines[2], lines[3]
	return left.upright() && right.upright() && upper.across() && lower.across() &&
		right.x > left.x && near(left.y, right.y) && near(left.height, right.height) &&
		near(upper.x, left.x) && near(lower.x, left.x) && near(upper.width, lower.width) &&
		math.Abs(upper.y-left.y-left.height) < thinLine && math.Abs(lower.y-left.y) < thinLine
}

// showsToken is whether a piece prints anything: an empty box holds a space.
func showsToken(piece *Node) bool {
	return slices.ContainsFunc(piece.Descendants(), func(part *Node) bool {
		return slices.Contains(altTokens, part.Name) && strings.TrimSpace(tokenString(part)) != ""
	})
}

// pinnedLine is the line that is all of a piece.
func pinnedLine(piece *Node) (tableauLine, bool) {
	x, _ := pointValue(piece, "lspace")
	y, _ := pointValue(piece, "voffset")
	inner := piece.Elements()
	if len(inner) != 1 || inner[0].Name != "mspace" || !inner[0].Has("mathbackground") {
		return tableauLine{}, false
	}
	width, wide := pointValue(inner[0], "width")
	height, high := pointValue(inner[0], "height")
	return tableauLine{x, y, width, height}, wide && high
}

// tableauIntent is the name of the boxes: the shape of a diagram, and what each row of a tableau holds.
func tableauIntent(rows [][]tableauBox, next *int) string {
	empty := !slices.ContainsFunc(rows, func(row []tableauBox) bool {
		return slices.ContainsFunc(row, func(box tableauBox) bool { return len(box.held) > 0 })
	})
	if empty {
		return "_" + strings.ReplaceAll(diagramName(rows), " ", "-")
	}
	if !nameable(rows) {
		return ""
	}
	var parts []string
	for index, row := range rows {
		parts = append(parts, "_"+tableauOrdinals[index]+"-row")
		if first := row[0].column; first > 1 {
			parts = append(parts, "_from-the-"+tableauOrdinals[first-1]+"-column")
		}
		for _, box := range row {
			if len(box.held) == 0 {
				parts = append(parts, "_empty-box")
				continue
			}
			*next++
			name := "speech-y" + strconv.Itoa(*next)
			box.held[0].SetAttribute("arg", name)
			parts = append(parts, "$"+name)
		}
	}
	return tableauPrefix + strings.Join(parts, ",") + tableauEnd
}

// nameable is whether there are words for each row and column, and one part in each box to name.
func nameable(rows [][]tableauBox) bool {
	return len(rows) <= len(tableauOrdinals) && !slices.ContainsFunc(rows, func(row []tableauBox) bool {
		return row[0].column > len(tableauOrdinals) || slices.ContainsFunc(row, func(box tableauBox) bool {
			return len(box.held) > 1 || len(box.held) == 1 && box.held[0].Has("arg")
		})
	})
}

// diagramName says the lengths of the rows, or the columns of each when they do not all begin at the left.
func diagramName(rows [][]tableauBox) string {
	skew := slices.ContainsFunc(rows, func(row []tableauBox) bool { return row[0].column > 1 })
	words := make([]string, len(rows))
	for index, row := range rows {
		first, last := row[0].column, row[len(row)-1].column
		switch {
		case !skew:
			words[index] = strconv.Itoa(last)
		case first == last:
			words[index] = "column " + strconv.Itoa(first)
		default:
			words[index] = "columns " + strconv.Itoa(first) + " to " + strconv.Itoa(last)
		}
	}
	kind := "Young diagram with rows of "
	switch {
	case len(rows) == 1 && len(rows[0]) == 1:
		return loneBox
	case skew:
		kind = "skew diagram with rows in "
	case len(rows) == 1:
		kind = "Young diagram with one row of "
	}
	if len(words) == 1 {
		return kind + words[0]
	}
	return kind + strings.Join(words[:len(words)-1], " ") + " and " + words[len(words)-1]
}

// tableauText is the name of a tableau in words, its boxes said by say; false for any other part.
func tableauText(node *Node, between string, say func(*Node) string) (string, bool) {
	intent := node.Get("intent")
	if strings.HasPrefix(intent, "_Young-diagram-") || strings.HasPrefix(intent, "_skew-diagram-") || intent == "_"+loneBox {
		return strings.ReplaceAll(intent[1:], "-", " "), true
	}
	list, ok := strings.CutPrefix(intent, tableauPrefix)
	if !ok {
		return "", false
	}
	var text strings.Builder
	text.WriteString("Young tableau")
	afterBox := false
	for part := range strings.SplitSeq(strings.TrimSuffix(list, tableauEnd), ",") {
		name, box := strings.CutPrefix(part, "$")
		words := strings.ReplaceAll(strings.TrimPrefix(part, "_"), "-", " ")
		if box {
			index := slices.IndexFunc(node.Elements(), func(piece *Node) bool { return piece.Get("arg") == name })
			if index < 0 {
				return "", false
			}
			words = strings.TrimSpace(say(node.Elements()[index]))
		}
		switch {
		case strings.HasSuffix(part, "-row"):
			text.WriteString(", " + words)
			afterBox = false
			continue
		case afterBox:
			text.WriteString(between + words)
		default:
			text.WriteString(" " + words)
		}
		afterBox = !strings.HasPrefix(part, "_from-the-")
	}
	return text.String() + ", end tableau", true
}
