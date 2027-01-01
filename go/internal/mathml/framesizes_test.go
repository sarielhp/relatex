package mathml

import (
	"slices"
	"testing"
)

func TestReadFrameSizes(t *testing.T) {
	const body, small = 655360, 458752
	line := `<mpadded width="0pt" height="0pt" depth="0pt" lspace="0pt" voffset="8pt"><mspace width="40pt" height="0.4pt" depth="0pt" mathbackground="#000000"/></mpadded>`
	box := func(letters string) string {
		return `<mpadded width="40pt" height="9pt" depth="3pt"><mrow>` + line +
			`<mpadded width="0pt" height="0pt" depth="0pt" lspace="3pt" voffset="0pt"><mrow>` + letters + `</mrow></mpadded></mrow></mpadded>`
	}
	glyphs := func(size int64) []PrintedGlyph {
		return []PrintedGlyph{{Text: "x", SizeSP: size}}
	}
	read := func(source string, size int64) []FrameSize {
		return ReadFrameSizes(ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">`+source+`</math>`), glyphs(size), body)
	}
	want := []FrameSize{{Path: "/math/mrow[1]/mpadded[1]", SizeSP: small}}
	if got := read(`<mrow>`+box(`<mi>x</mi>`)+`</mrow>`, small); !slices.Equal(got, want) {
		t.Errorf("small print: %v", got)
	}
	for name, source := range map[string]string{
		"a script":        `<msub><mi></mi>` + box(`<mi>x</mi>`) + `</msub>`,
		"a smaller style": `<mstyle scriptlevel="1">` + box(`<mi>x</mi>`) + `</mstyle>`,
		"a fraction only": box(`<mfrac><mi>x</mi><mn></mn></mfrac>`),
		"no line":         `<mpadded width="40pt" height="9pt" depth="3pt"><mi>x</mi></mpadded>`,
	} {
		if got := read(source, small); len(got) != 0 {
			t.Errorf("%s has a size: %v", name, got)
		}
	}
	if got := read(box(`<mi>x</mi>`), body); len(got) != 0 {
		t.Errorf("normal print has a size: %v", got)
	}
}
