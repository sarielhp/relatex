package pdfpaint

import (
	"math"
	"slices"
)

// places groups boxes by a number of theirs, so that those near a place are found without reading them all: a picture may hold a hundred
// thousand lines.
type places struct {
	step float64
	at   map[int64][]int
}

// placesOf groups count boxes; step is at least how far from a place a box still counts as near it.
func placesOf(count int, step float64, place func(int) float64) places {
	found := places{step: step, at: map[int64][]int{}}
	for index := range count {
		cell := found.cell(place(index))
		found.at[cell] = append(found.at[cell], index)
	}
	return found
}

func (p places) cell(place float64) int64 { return int64(math.Floor(place / p.step)) }

// near gives the boxes that may be near a place, in their order.
func (p places) near(place float64) []int {
	cell := p.cell(place)
	found := slices.Concat(p.at[cell-1], p.at[cell], p.at[cell+1])
	slices.Sort(found)
	return found
}
