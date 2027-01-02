package mathml

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// printed are characters of size 10, each as "text@y" with the height and depth of a letter; "text@y:height:depth" says others.
func printed(source string) []PrintedGlyph {
	glyphs := []PrintedGlyph{}
	for field := range strings.FieldsSeq(source) {
		glyph := PrintedGlyph{Page: 1, Height: 7, Depth: 2, Size: 10}
		text, place, _ := strings.Cut(field, "@")
		glyph.Text = text
		if _, err := fmt.Sscanf(place, "%f:%f:%f", &glyph.Y, &glyph.Height, &glyph.Depth); err != nil && !strings.Contains(err.Error(), "EOF") {
			panic(err)
		}
		glyphs = append(glyphs, glyph)
	}
	return glyphs
}

func arrayOf(rows ...string) string {
	var out strings.Builder
	for _, row := range rows {
		out.WriteString("<mtr>")
		for cell := range strings.SplitSeq(row, "&") {
			out.WriteString("<mtd><mrow>" + cell + "</mrow></mtd>")
		}
		out.WriteString("</mtr>")
	}
	return "<mtable>" + out.String() + "</mtable>"
}

func TestReadArrayRows(t *testing.T) {
	fraction, dots := `<mfrac><mi>x</mi><mi>y</mi></mfrac>`, `<mpadded width="3pt" height="15pt" depth="0pt"><mrow><mpadded voffset="8pt"><mtext>.</mtext></mpadded>`+
		`<mpadded voffset="0pt"><mtext>.</mtext></mpadded></mrow></mpadded>`
	for name, test := range map[string]struct {
		source, glyphs, want string
	}{
		"letters: the free space between two rows is shared": {`<mi>A</mi>` + arrayOf("<mi>𝑎</mi>&<mi>b</mi>", "<mi>c</mi>&<mi>d</mi>"),
			"A@106 a@100 b@100 c@112 d@112", "/math/mtable[1]/mtr[1] 0.8400em 0.3500em; /math/mtable[1]/mtr[2] 0.8500em 0.3600em"},
		"more space by the author": {arrayOf("<mi>a</mi>", "<mi>c</mi>"), "a@100 c@120", "mtr[1] 0.8400em 0.7500em; mtr[2] 1.2500em 0.3600em"},
		"rows closer than a line":  {arrayOf("<mi>a</mi>", "<mi>c</mi>"), "a@100 c@110", "mtr[1] 0.7000em 0.2500em; mtr[2] 0.7500em 0.3000em"},
		"a fraction reaches further than its row's line": {arrayOf("<mi>a</mi>", "<mi>c</mi>"+fraction), "a@100 c@118 x@111 y@125",
			"mtr[1] 0.8400em 0.3000em; mtr[2] 1.5000em 0.9000em"},
		"a large operator hangs off the line": {arrayOf(`<mo>∑</mo><mi>a</mi>`, `<mi>c</mi>`), "∑@92:0:10 a@100 c@112",
			"mtr[1] 0.8400em 0.3500em; mtr[2] 0.8500em 0.3600em"},
		"a large operator in \\operatorname hangs too": {arrayOf(`<mi>∑</mi><mi>a</mi>`, `<mi>c</mi>`), "∑@92:0:10 a@100 c@112",
			"mtr[1] 0.8400em 0.3500em; mtr[2] 0.8500em 0.3600em"},
		"the centred colon of a definition": {arrayOf(`<mi>a</mi><mo>:</mo><mo>≡</mo><mi>b</mi>`, `<mi>c</mi>`), "a@100 :@99.7 ≡@100 b@100 c@112",
			"mtr[1] 0.8400em 0.3500em; mtr[2] 0.8500em 0.3600em"},
		"a sum with an integral hangs too": {arrayOf(`<mo>⨋</mo><mi>a</mi>`, `<mi>c</mi>`), "⨋@92:0:10 a@100 c@116",
			"mtr[1] 0.8400em 0.5500em; mtr[2] 1.0500em 0.3600em"},
		"a tall delimiter beside the line": {arrayOf(`<mi>a</mi><mo>[</mo><mi>b</mi>`, `<mi>c</mi>`), "a@100 [@92:0:12 b@100 c@112",
			"mtr[1] 0.8400em 0.4500em; mtr[2] 0.7500em 0.3600em"},
		"TeX's box of dots is higher than its ink": {arrayOf("<mi>a</mi>", dots, "<mi>c</mi>"), "a@100 .@110:1:0 .@118:1:0 c@130",
			"mtr[1] 0.8400em 0.2500em; mtr[2] 1.5500em 0.2500em; mtr[3] 0.9500em 0.3600em"},
		"an author's strut": {arrayOf("<mi>a</mi>", `<mspace width="0pt" height="14pt" depth="0pt"/><mi>c</mi>`), "a@100 c@118",
			"mtr[1] 0.8400em 0.3000em; mtr[2] 1.5000em 0.3600em"},
		"a row without a character stands between its neighbours": {arrayOf("<mi>a</mi>", "", "<mi>c</mi>"), "a@100 c@124",
			"mtr[1] 0.8400em 0.7000em; mtr[2] 0.5000em 0.2500em; mtr[3] 0.9500em 0.3600em"},
		"an array in an array": {arrayOf("<mi>A</mi>&"+arrayOf("<mi>a</mi>", "<mi>c</mi>"), "<mi>B</mi>"), "A@100 a@94 c@106 B@118",
			"mtr[1] 1.4400em 1.0300em; /math/mtable[1]/mtr[1]/mtd[2]/mrow[1]/mtable[1]/mtr[1] 0.8400em 0.3500em; mtr[2] 0.8500em 0.3600em; mtr[2] 0.7700em 0.3600em"},
		"a ligature is two letters": {arrayOf("<msub><mi>refl</mi><mi>loop</mi></msub>", "<mi>c</mi>"), "r@100 e@100 ﬂ@100 l@102 o@102 o@102 p@102 c@112",
			"mtr[1] 0.8400em 0.4500em; mtr[2] 0.7500em 0.3600em"},
		"a row's letters on two lines":         {arrayOf("<mi>a</mi><mi>b</mi>", "<mi>c</mi>"), "a@100 b@103 c@112", ""},
		"rows on one line":                     {arrayOf("<mi>a</mi>", "<mi>c</mi>"), "a@100 c@100", ""},
		"a last row that is nowhere":           {arrayOf("<mi>a</mi>", "<mi>c</mi>"), "a@100", ""},
		"one row":                              {arrayOf("<mi>a</mi>&<mi>c</mi>"), "a@100 c@100", ""},
		"a letter in a script is not the line": {arrayOf("<msup><mi>a</mi><mn>2</mn></msup>", "<mi>c</mi>"), "a@100 2@96 c@112", "mtr[1] 1.1000em 0.3500em; mtr[2] 0.8500em 0.3600em"},
	} {
		got := []string{}
		wanted := strings.Split(test.want, "; ")
		for index, row := range ReadArrayRows(ParsePaper(`<math xmlns="`+Namespace+`">`+test.source+`</math>`), printed(test.glyphs)) {
			path := row.Path
			if index < len(wanted) && !strings.HasPrefix(wanted[index], "/") {
				path = path[strings.LastIndex(path, "/")+1:]
			}
			got = append(got, path+" "+row.Height+" "+row.Depth)
		}
		if strings.Join(got, "; ") != test.want {
			t.Errorf("%s:\n got %s\nwant %s", name, strings.Join(got, "; "), test.want)
		}
	}
}

// A letter whose place is not known says nothing of the rows.
func TestRowsOfLettersWithoutAPlace(t *testing.T) {
	glyphs := printed("a@100 c@112")
	glyphs[1].Unplaced = true
	if rows := ReadArrayRows(ParsePaper(`<math xmlns="`+Namespace+`">`+arrayOf("<mi>a</mi>", "<mi>c</mi>")+`</math>`), glyphs); len(rows) != 0 {
		t.Errorf("%+v", rows)
	}
	// In a coloured frame none has a place on the page, and all stand as they should beside each other.
	glyphs[0].Unplaced = true
	if rows := ReadArrayRows(ParsePaper(`<math xmlns="`+Namespace+`">`+arrayOf("<mi>a</mi>", "<mi>c</mi>")+`</math>`), glyphs); len(rows) != 2 {
		t.Errorf("in a frame: %+v", rows)
	}
}

// A character printed as another sign has no glyph, and takes none from those after it: the full stop stays that of the formula, not the one in
// the number behind it (books/0010).
func TestACharacterWithoutAGlyphPassesNoneOver(t *testing.T) {
	characters := []formulaCharacter{{text: "b"}, {text: "‖"}, {text: "."}}
	glyphs := []PrintedGlyph{}
	for _, text := range []string{"b", "∥", ".", "(", "1", ".", "1", ")"} {
		glyphs = append(glyphs, PrintedGlyph{Text: text})
	}
	if matched := matchCharacters(characters, glyphs); !slices.Equal(matched, []int{0, -1, 2}) {
		t.Errorf("matched %v, want the formula's own full stop", matched)
	}
}

// The row with a stretched bracket has most of the free space beside it: the reader's font may have the bracket only larger (books/0010).
func TestAStretchedBracketHasMostOfTheFreeSpace(t *testing.T) {
	row := func(y float64, stretched bool) printedRow {
		return printedRow{y: y, height: 8, depth: 2, size: 10, stretched: stretched}
	}
	for _, try := range []struct {
		above, below  bool
		height, depth float64
	}{{false, false, 13, 7}, {true, true, 13, 7}, {false, true, 15.5, 4.5}, {true, false, 10.5, 9.5}} {
		heights, depths := rowRooms([]printedRow{row(0, try.above), row(20, try.below)})
		if heights[1] != try.height || depths[0] != try.depth {
			t.Errorf("%v: %v above the lower row and %v below the upper one", try, heights[1], depths[0])
		}
	}
	for attribute, want := range map[string]bool{`data-relatex-height="2.5"`: true, `data-relatex-height="1.000"`: false, "": false} {
		if got := stretches(ParsePaper(`<math xmlns="` + Namespace + `"><mrow><mo fence="true" ` + attribute + `>(</mo></mrow></math>`)); got != want {
			t.Errorf("a bracket with %q is stretched: %v", attribute, got)
		}
	}
}
