package typstmath

import (
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// pictureElement stands in a formula's MathML where a drawing is printed; its text is the drawing's Typst markup.
const pictureElement = "picture"

// PictureSlot is the box a formula has where TeX set a drawing.
type PictureSlot = mathexport.PictureBox

// PictureSlots are the formula's boxes where a drawing may stand, in order.
func PictureSlots(mathml string) []PictureSlot {
	_, slots := mathexport.PictureBoxes(mathml)
	return slots
}

// Pictures are the drawings the display formulas hold: the model keeps a drawing beside its formula, whose MathML
// has an empty box in its place (PictureSlot). The blocks unit fills it once, before the first pass.
type Pictures struct {
	// Slots are the drawings by formula and by the index of the formula's box.
	Slots map[string]map[int]*paperdoc.Span
	// ByDisplay are all drawings a display prints, in order: those of its boxes and its other own ones.
	ByDisplay map[string][]*paperdoc.Span
	// Markup is a drawing's markup in a line.
	Markup func(span *paperdoc.Span) string
}

// WithPictures is the MathML of the formula id with the drawings it holds in their boxes.
func (m *MathWriter) WithPictures(id, mathml string) string {
	held := m.Pictures.Slots[id]
	if len(held) == 0 {
		return mathml
	}
	drawn := make(map[int]string, len(held))
	for index, span := range held {
		drawn[index] = m.Pictures.Markup(span)
	}
	return FillPictures(mathml, drawn)
}

// FillPictures is the MathML with the markup given for a slot (by its index) in the slot's place.
func FillPictures(mathml string, markup map[int]string) string {
	root, slots := mathexport.PictureBoxes(mathml)
	if len(markup) == 0 || root == nil {
		return mathml
	}
	for index, slot := range slots {
		if text, ok := markup[index]; ok {
			slot.Replace(pictureElement, text)
		}
	}
	return root.String()
}
