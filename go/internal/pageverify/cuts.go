package pageverify

import (
	"math"
	"strings"
)

// What of a formula the reader does not see at first: signs that a box around the formula cuts off, and a formula
// that leaves the column of the text (cuts.rb). Signs that are cut off whole are not on the page (lost). All in
// the page's pixels.

const (
	// How much of a sign's height, and how many pixels of it, may be hidden.
	cutShare  = 0.2
	cutPixels = 1.5
	// How far, in em, a formula may reach beyond the column of the text.
	beyondColumn = 0.5
)

// View is the box around a formula that cuts off what leaves it; Scrolls: the reader can move it sideways.
type View struct {
	Left    float64 `json:"left"`
	Right   float64 `json:"right"`
	Top     float64 `json:"top"`
	Bottom  float64 `json:"bottom"`
	Scrolls bool    `json:"scrolls"`
	// Small: it can be moved, but is a small box, as in a table's cell.
	Small bool `json:"small"`
}

func cutFindings(shown DrawnFormula) []fault {
	var signs []DrawnSign
	for _, sign := range shown.Signs {
		if !sign.Bar {
			signs = append(signs, sign)
		}
	}
	view := shown.View
	if view == nil {
		return beyondFault(signs, shown.Column)
	}
	found := hiddenSigns(signs, "top", func(sign DrawnSign) float64 { return view.Top - sign.Top })
	found = append(found, hiddenSigns(signs, "bottom", func(sign DrawnSign) float64 { return sign.Bottom - view.Bottom })...)
	return append(found, asideSigns(signs, view)...)
}

func hiddenSigns(signs []DrawnSign, side string, reach func(DrawnSign) float64) []fault {
	var cut []DrawnSign
	for _, sign := range signs {
		if far := reach(sign); far > cutPixels && far > float64(cutShare*(sign.Bottom-sign.Top)) {
			cut = append(cut, sign)
		}
	}
	if len(cut) == 0 {
		return nil
	}
	return []fault{{kind: "cut", text: namedCut(cut) + " cut off at the " + side}}
}

// asideSigns: a display wider than the column scrolls in its own box, which the keyboard reaches (decision 094):
// it is told apart.
func asideSigns(signs []DrawnSign, view *View) []fault {
	var out []DrawnSign
	for _, sign := range signs {
		if sign.Right > view.Right+cutPixels || sign.Left < view.Left-cutPixels {
			out = append(out, sign)
		}
	}
	switch {
	case len(out) == 0:
		return nil
	case view.Scrolls:
		return []fault{{kind: "scrolls", text: namedCut(out) + " seen only after scrolling"}}
	case view.Small:
		return []fault{{kind: "cut", text: namedCut(out) + " seen only after scrolling the small box around the formula"}}
	}
	return []fault{{kind: "cut", text: namedCut(out) + " cut off at the side"}}
}

func beyondFault(signs []DrawnSign, column *float64) []fault {
	if len(signs) == 0 || column == nil {
		return nil
	}
	right := math.Inf(-1)
	for _, sign := range signs {
		right = max(right, sign.Right)
	}
	reach := (right - *column) / drawnUnit(signs)
	if reach <= beyondColumn {
		return nil
	}
	return []fault{{kind: "wide", text: "the formula reaches " + number(round(reach, 1)) + " em beyond the column of the text"}}
}

func namedCut(signs []DrawnSign) string {
	var texts []string
	for _, sign := range signs[:min(len(signs), 20)] {
		texts = append(texts, sign.Text)
	}
	verb := "are"
	if len(signs) == 1 {
		verb = "is"
	}
	return "«" + strings.Join(texts, " ") + "» " + verb
}
