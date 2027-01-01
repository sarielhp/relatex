package mathexport

import (
	"reflect"
	"strings"
	"testing"
)

const (
	emptyMark   = `<mpadded depth="0pt" height="0pt" lspace="10pt" voffset="0pt" width="0pt"><mspace depth="0pt" height="0pt" width="0pt"/></mpadded>`
	placedC     = `<mpadded depth="0pt" height="0pt" lspace="6pt" voffset="-2pt" width="0pt"><mtext>C</mtext></mpadded>`
	diagramBox  = `<mpadded depth="23pt" height="28pt" width="55pt"><mrow><mpadded depth="0pt" height="0pt" lspace="0pt" voffset="18pt" width="0pt"><mpadded depth="42pt" height="10pt" width="55pt"><mrow>` + emptyMark + placedC + emptyMark + `</mrow></mpadded></mpadded></mrow></mpadded>`
	emptyBox    = `<mpadded depth="3pt" height="11pt" voffset="-3pt" width="23pt"><mspace depth="0pt" height="14pt" width="23pt"/></mpadded>`
	scaledBox   = `<mpadded depth="0pt" height="42pt" width="56pt"><mrow><mpadded depth="0pt" height="0pt" lspace="0pt" voffset="0pt" width="0pt"><mspace depth="0pt" height="240pt" width="320pt"/></mpadded></mrow></mpadded>`
	ruleInBox   = `<mpadded depth="0pt" height="14pt" width="23pt"><mspace depth="0pt" height="14pt" mathbackground="#000000" width="23pt"/></mpadded>`
	wordsInBox  = `<mpadded depth="0pt" height="7pt" width="30pt"><mrow>` + placedC + placedC + placedC + `</mrow></mpadded>`
	otherSizeIn = `<mpadded depth="0pt" height="14pt" width="23pt"><mspace depth="0pt" height="5pt" width="23pt"/></mpadded>`
)

// The boxes that may hold a picture (books/0007, "D = " beside an xy-pic diagram).
func TestPictureBoxes(t *testing.T) {
	formula := `<math><mi>D</mi>` + ruleInBox + diagramBox + wordsInBox + `<mrow>` + emptyBox + otherSizeIn + scaledBox + `</mrow></math>`
	_, boxes := PictureBoxes(formula)
	got := [][4]any{}
	for _, box := range boxes {
		got = append(got, [4]any{box.Width, box.Height, box.Depth, box.Drawn})
	}
	want := [][4]any{{55.0, 28.0, 23.0, true}, {23.0, 11.0, 3.0, false}, {56.0, 42.0, 0.0, false}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("boxes %v, want %v", got, want)
	}
}

// A marked box is found again in the formula the page shows, whose boxes are written anew, and the marks are gone.
func TestPictureMarks(t *testing.T) {
	formula := `<math><mi>D</mi>` + diagramBox + scaledBox + `</math>`
	root := ParseRaw(formula)
	MarkPictureBoxes(root, formula, []int{0, 1})
	shown, ways := TakePictureMarks(ProjectPageMeanings(root, nil, nil, "", nil, nil))
	if want := map[int][]int{0: {2}, 1: {3}}; !reflect.DeepEqual(ways, want) {
		t.Errorf("ways %v, want %v", ways, want)
	}
	if strings.Contains(shown, pictureMark) || strings.Contains(shown, "320") || !strings.Contains(shown, "C</mtext>") {
		t.Errorf("formula %s, want no marks, no size of the image itself and the letters of the diagram", shown)
	}
}
