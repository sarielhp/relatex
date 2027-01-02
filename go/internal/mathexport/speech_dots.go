package mathexport

// \vdots and \ddots print three periods. A speech engine reads them as three points, between the entries of a matrix; the page
// has one sign for each, which it names.

// verticalDots writes \vdots as one sign: three periods of one box, each straight above the next at one distance. Fonts
// centre that sign on the axis, a quarter em above the baseline; the middle of TeX's three is half a distance higher.
func verticalDots(row *Node) bool {
	places := row.Elements()
	if len(places) != 3 {
		return false
	}
	pieces := [3]textPiece{}
	for index, place := range places {
		piece, ok := placedPeriod(place)
		if !ok || index > 0 && !near(piece.x, pieces[0].x) {
			return false
		}
		pieces[index] = piece
	}
	first, second := pieces[0].y-pieces[1].y, pieces[1].y-pieces[2].y
	if first <= sameLength || !near(first, second) {
		return false
	}
	setDots(places[2], pieces, "⋮")
	setPoints(places[2], "voffset", pieces[2].y+float64(second/2))
	row.setElements(places[2:])
	return true
}

// diagonalDots writes \ddots as one sign: three raised periods with one space between them, each as much below the one before.
// The sign takes the room of the three periods, and the spaces stay. In a row with a printed distance it reaches as high as the first: the
// blank LaTeX leaves above that one is in the distance, and a second time would move the row down (papers/0157). Any other row needs it
// (papers3/0595). LaTeX puts the last period one point above the baseline and each other three points higher, and the middle two points above
// that of the font's sign.
func diagonalDots(row *Node) {
	if row.Name != "mrow" {
		return
	}
	parts := row.Elements()
	for index := 0; index+5 <= len(parts); index++ {
		pieces := [3]textPiece{}
		found := gapWidth(parts[index+1]) != "" && gapWidth(parts[index+1]) == gapWidth(parts[index+3])
		for number := range pieces {
			var ok bool
			pieces[number], ok = raisedPeriod(parts[index+2*number])
			found = found && ok
		}
		first, second := pieces[0].y-pieces[1].y, pieces[1].y-pieces[2].y
		if !found || first <= sameLength || !near(first, second) {
			continue
		}
		box := parts[index]
		width, _ := pointValue(box, "width")
		setDots(box, pieces, "⋱")
		appendStyle(box.Elements()[0], diagonalRoom)
		setPoints(box, "width", float64(3*width))
		setPoints(box, "voffset", pieces[2].y+float64(second/3))
		if box.Has("height") && inPrintedRow(row) {
			setPoints(box, "height", pieces[0].y+float64(second/2))
		}
		kept := append([]*Node{}, parts[:index]...)
		kept = append(kept, parts[index+1], box, parts[index+3])
		row.setElements(append(kept, parts[index+5:]...))
		parts = row.Elements()
	}
}

// inPrintedRow tells that the row of the array around an element has the distance the document records for it.
func inPrintedRow(node *Node) bool {
	for node != nil && node.Name != "mtr" {
		node = node.Parent
	}
	return node != nil && node.room != nil
}

// diagonalRoom centres the font's sign, 0.613 em wide, in the room of three periods, 0.834 em.
const diagonalRoom = "padding-inline:0.11em"

// setDots puts one sign for three periods into a box, with the ink of all three.
func setDots(box *Node, pieces [3]textPiece, sign string) {
	dots := pieces[2].text
	dots.join(pieces[0].text)
	dots.join(pieces[1].text)
	dots.SetText(sign)
	box.setElements([]*Node{dots})
}

// gapWidth is the width of an empty space; "" for anything else.
func gapWidth(space *Node) string {
	if space.Name != "mspace" || len(space.Attrs) != 1 {
		return ""
	}
	return space.Get("width")
}

// placedPeriod is a period pinned in its box, as a word is or in a box of its own.
func placedPeriod(place *Node) (textPiece, bool) {
	if !pinnedPiece(place) {
		return textPiece{}, false
	}
	x, _ := pointValue(place, "lspace")
	y, _ := pointValue(place, "voffset")
	period := lonePeriod(place)
	return textPiece{text: period, x: x, y: y}, period != nil
}

// raisedPeriod is a period in a box that stands in a row, at some height.
func raisedPeriod(box *Node) (textPiece, bool) {
	y, raised := pointValue(box, "voffset")
	width, wide := pointValue(box, "width")
	if box.Name != "mpadded" || box.Has("lspace") || !raised || !wide || width <= 0 {
		return textPiece{}, false
	}
	period := lonePeriod(box)
	return textPiece{text: period, y: y}, period != nil
}

// lonePeriod is the period that is all of a box, in boxes that do not move it; nil when there is anything else. In a script each period of
// \vdots is a formula in the size of the text (decision 246).
func lonePeriod(box *Node) *Node {
	for {
		inner := box.Elements()
		if len(inner) != 1 {
			return nil
		}
		box = inner[0]
		switch box.Name {
		case "mtext", "mo":
			if tokenString(box) != "." || len(box.Elements()) != 0 {
				return nil
			}
			return box
		case "mrow":
		case "mstyle":
			if len(box.Attrs) != 1 || box.Get("scriptlevel") != "0" {
				return nil
			}
		case "mpadded":
			x, _ := pointValue(box, "lspace")
			y, _ := pointValue(box, "voffset")
			if x != 0 || y != 0 {
				return nil
			}
		default:
			return nil
		}
	}
}
