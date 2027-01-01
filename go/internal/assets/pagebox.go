package assets

import (
	"math"
	"strconv"
	"strings"
)

// The crop box of a picture's page may be larger than its media box (Ipe writes such pages for a drawing that reaches over the paper). TeX
// takes the box as it is and prints all in it; MuPDF from 1.24 on cuts it to the media box, and the smaller drawing was stretched over the
// place of the whole (books/0004, Figure 42.4). Such a page is drawn again with a media box that holds the crop box.

// boxTolerance is how far (bp) the sides of a drawn page may differ from the box TeX took: MuPDF writes some sizes as whole points.
const boxTolerance = 1

// drawnSize are the sides of a page that mutool drew, from its viewBox or its width and height.
func drawnSize(root *rxNode) (sides [2]float64, known bool) {
	var texts []string
	if box, has := root.attribute("viewBox"); has {
		if texts = strings.Fields(box); len(texts) == 4 {
			texts = texts[2:]
		}
	} else {
		for _, name := range []string{"width", "height"} {
			value, _ := root.attribute(name)
			texts = append(texts, strings.TrimSpace(lengthSuffix.ReplaceAllString(value, "")))
		}
	}
	if len(texts) != 2 {
		return sides, false
	}
	for index, text := range texts {
		number, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return sides, false
		}
		sides[index] = number
	}
	return sides, true
}

// cutToMedia tells that a page was drawn smaller than the box TeX took; a turned page has its sides the other way round.
func cutToMedia(drawn [2]float64, width, height float64) bool {
	smaller := func(across, down float64) bool {
		return drawn[0] <= across+boxTolerance && drawn[1] <= down+boxTolerance && math.Max(across-drawn[0], down-drawn[1]) > boxTolerance
	}
	return smaller(width, height) && !(math.Abs(drawn[0]-height) <= boxTolerance && math.Abs(drawn[1]-width) <= boxTolerance)
}
