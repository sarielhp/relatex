package pagetext

import (
	"math"
	"strconv"
)

// Everything printed stands within the window (edge.rb): what a reader reaches only by scrolling sideways, or
// not at all, is told, one finding for each box that scrolls.

var boxNames = map[string]string{"table": "a table", "display": "a display", "text": "the running text"}

// Beyond is a box of the page of which something stands beyond the right edge (drawn_text.js).
type Beyond struct {
	Where string  `json:"where"`
	Count int     `json:"count"`
	By    float64 `json:"by"`
	Text  string  `json:"text"`
	// Empty: only space stands there, so that the box scrolls to nothing.
	Empty  bool    `json:"empty"`
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Height float64 `json:"height"`
}

func (b Beyond) spot() *Spot {
	return &Spot{Left: b.Left, Top: b.Top, Right: Width, Bottom: b.Top + b.Height}
}

// wideWindow is how much more room, in px, a table or a display has beside it in a window 1440 px wide than in the one the page is drawn in
// (1200 px): it is seen whole there, without scrolling (papers2/0309).
const wideWindow = 120

func (b Beyond) seenWhole() bool { return b.Where != "text" && b.By <= wideWindow }

func edgeFindings(beyond []Beyond) []finding {
	var found []finding
	for _, box := range beyond {
		text := []rune(box.Text)
		if box.Empty {
			found = append(found, finding{kind: "scrolls", text: boxNames[box.Where] + " can be moved sideways by up to " + strconv.Itoa(int(math.Round(box.By))) +
				" px, with nothing to see there: «" + string(text[:min(len(text), 100)]) + "»", shown: box.spot()})
			continue
		}
		if box.seenWhole() {
			continue
		}
		found = append(found, finding{kind: "beyond", text: boxNames[box.Where] + " stands up to " +
			strconv.Itoa(int(math.Round(box.By))) + " px beyond the right edge (" + strconv.Itoa(box.Count) +
			" places): «" + string(text[:min(len(text), 100)]) + "»", shown: box.spot()})
	}
	return found
}
