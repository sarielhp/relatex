package mathexport

import (
	"strings"
	"testing"
)

func TestStackedRelationsAreOneSign(t *testing.T) {
	cell := func(sign string) string {
		return `<mtr><mtd><mrow><mspace height="0.5em" width="0pt"/><mo lspace="0" rspace="0">` + sign + `</mo></mrow></mtd></mtr>`
	}
	table := func(rows ...string) string { return `<mtable>` + strings.Join(rows, "") + `</mtable>` }
	box := func(attributes, sign string) string {
		return `<mpadded depth="0pt" height="5pt" ` + attributes + `><mrow><mo lspace="0" rspace="0">` + sign + `</mo></mrow></mpadded>`
	}
	const joined = "<mi>a</mi><mo lspace='0' rspace='0'>≲</mo><mi>b</mi>"
	for source, one := range map[string]bool{
		table(cell("&lt;"), cell("∼")): true,
		box(`width="0pt"`, "&lt;") + `<mspace width="0.167em"/>` + box(`voffset="-4pt" width="6pt"`, "∼"): true,
		table(cell("∼"), cell("&lt;")):                                                    false,
		table(cell("&lt;"), cell("∼"), cell("∼")):                                         false,
		box(`width="7pt"`, "&lt;") + box(`voffset="-4pt" width="6pt"`, "∼"):               false,
		box(`width="0pt"`, "&lt;") + box(`voffset="4pt" width="6pt"`, "∼"):                false,
		`<mtable><mtr><mtd><mi>a</mi><mo>&lt;</mo></mtd></mtr>` + cell("∼") + `</mtable>`: false,
	} {
		root := ParseRaw("<math><mrow><mi>a</mi>" + source + "<mi>b</mi></mrow></math>")
		if got := joinArrows(root); got != one || strings.Contains(root.String(), joined) != one {
			t.Errorf("%s: %v %s", source, got, root.String())
		}
	}
}

// A column of two relations between brackets is a column; beside a letter the same table is the sign.
func TestAColumnBetweenBracketsStays(t *testing.T) {
	const table = `<mtable><mtr><mtd><mo>&lt;</mo></mtd></mtr><mtr><mtd><mo>∼</mo></mtd></mtr></mtable>`
	for body, one := range map[string]bool{table: false, `<mspace width="-4.981pt"/>` + table + `<mspace width="-4.981pt"/>`: false, table + "<mn>5</mn>": true, "<mi>r</mi>" + table: true} {
		root := ParseRaw(`<math><mrow><mo fence="true">(</mo>` + body + `<mo fence="true">)</mo></mrow></math>`)
		if got := joinArrows(root); got != one {
			t.Errorf("%s: %v %s", body, got, root.String())
		}
	}
}
