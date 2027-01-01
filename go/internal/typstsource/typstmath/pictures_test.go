package typstmath

import (
	"strings"
	"testing"
)

const (
	slotOne  = `<mpadded depth="12.180687pt" height="17.162007pt" voffset="-12.180687pt" width="11.320722pt"><mspace depth="0.000000pt" height="29.342693pt" width="11.320722pt"/></mpadded>`
	notSlots = `<mspace width="9.963pt"/><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mspace depth="0.000000pt" height="5.000000pt" mathbackground="#000000" width="4.000000pt"/></mpadded>` +
		`<mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="11.457036pt" width="0pt"><mspace depth="0.000000pt" height="0.000000pt" width="0.000000pt"/></mpadded>`
)

// A drawing's markup is written in its box's place, with its quotes and commas as they are.
func TestFillPicturesWritesTheDrawingInItsBox(t *testing.T) {
	mathml := `<math display="block"><mi>a</mi>` + notSlots + slotOne + `<mo>=</mo><msup><mrow><mo>(</mo>` + slotOne + `<mo>)</mo></mrow><mn>2</mn></msup></math>`
	slots := PictureSlots(mathml)
	if len(slots) != 2 || slots[0].Width != 11.320722 || slots[0].Height != 17.162007 || slots[0].Depth != 12.180687 {
		t.Fatalf("slots = %+v, want the two boxes and their size", slots)
	}
	drawing := `#box(width: 1pt)[#image("figs/a.svg", alt: "x < y, z")]`
	if got := (&MathWriter{}).Convert(FillPictures(mathml, map[int]string{1: drawing})); strings.Count(got, drawing) != 1 || !strings.Contains(got, "attach(( "+drawing+" ), t: 2)") {
		t.Errorf("formula = %q, want the drawing in its parentheses", got)
	}
	if got := FillPictures(mathml, nil); got != mathml {
		t.Errorf("a formula without drawings changed: %q", got)
	}
}
