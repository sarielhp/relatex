package assets

import (
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
)

// A picture may be larger than the box its author gave it (bb=0 0 6.95in 5.54in without clip, papers6/0625): TeX prints the part beyond the
// box too, a browser cuts it off. The whole picture is shown, a little smaller, where little of it stands beyond; more than that is mostly
// the empty paper around a drawing.

const (
	leastOverhang = 0.5  // bp
	mostOverhang  = 0.15 // of the side of the box
)

// shownPart is the viewBox of a placed picture: its box, or that with the parts of a PDF beyond it.
func (d *Derivatives) shownPart(placement decodedPlacement, canvas []string) string {
	own := "0 0 " + strings.Join(canvas, " ")
	if placement.clip || d.mime != "application/pdf" {
		return own
	}
	width, height := geometry.SPToBP(placement.widthSP), geometry.SPToBP(placement.heightSP)
	right := placement.sourceBoxBP[2].sub(placement.sourceBoxBP[0]).float64()
	bottom := placement.sourceBoxBP[3].sub(placement.sourceBoxBP[1]).float64()
	left, top, m := 0.0, 0.0, placement.matrix
	farX, farY := width, height
	for _, corner := range [][2]float64{{0, 0}, {right, 0}, {0, bottom}, {right, bottom}} {
		x, y := float64(m[0]*corner[0])+float64(m[2]*corner[1])+m[4], float64(m[1]*corner[0])+float64(m[3]*corner[1])+m[5]
		left, farX, top, farY = min(left, x), max(farX, x), min(top, y), max(farY, y)
	}
	across, down := max(-left, farX-width), max(-top, farY-height)
	if max(across, down) < leastOverhang || across > mostOverhang*width || down > mostOverhang*height {
		return own
	}
	return strings.Join([]string{formatFloatG(left), formatFloatG(top), formatFloatG(farX - left), formatFloatG(farY - top)}, " ")
}
