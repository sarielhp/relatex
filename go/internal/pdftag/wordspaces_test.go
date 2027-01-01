package pdftag

import (
	"maps"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pdffonts"
)

// marked shows a text with its joints: "_" for a space after a rune, "^" for one before it.
func marked(text *readingText) string {
	var out strings.Builder
	for at, r := range text.runes {
		if text.before[at] {
			out.WriteByte('^')
		}
		out.WriteRune(r)
		if text.after[at] {
			out.WriteByte('_')
		}
	}
	return out.String()
}

func TestSpacesOfALeafsPieces(t *testing.T) {
	formula := piece{leaf: "f", kind: pieceMath, text: "x"}
	text := func(s string) piece { return piece{leaf: "p", kind: pieceText, text: s} }
	for want, pieces := range map[string][]piece{
		"the_sum":    {text("the  sum")},
		"I_am":       {text("I"), text(" am")},
		"INTRO":      {text("I"), text("NTRO")},
		"see_^now":   {text("see "), formula, text(" now")},
		"see_,_now":  {text("see "), formula, text(", now")},
		"a_b":        {text("a "), text(" b")},
		"well-known": {text("well-known")},
		"so":         {text(" so ")},
		"^is":        {formula, text(" is ")},
	} {
		if got := marked(readingTexts(pieces)["p"]); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestGlyphsBesideTheText(t *testing.T) {
	for _, test := range []struct {
		read, model string
		want        []int
	}{
		{"iden-tically", "identically", []int{0, 1, 2, 3, -1, 4, 5, 6, 7, 8, 9, 10}},
		{"well-known", "well-known", []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}},
		{"ABC", "aBc", []int{0, 1, 2}},
		{"ab‖cd", "ab∥cd", []int{0, 1, -1, 3, 4}},
		{"abcd", "abXYcd", []int{0, 1, 4, 5}},
	} {
		var read []readRune
		for _, r := range test.read {
			read = append(read, readRune{r: r})
		}
		got := besides(read, []rune(test.model))
		for at := range got {
			if got[at] != test.want[at] {
				t.Errorf("%s beside %s: %v, want %v", test.read, test.model, got, test.want)
				break
			}
		}
	}
}

// jointTagger is a tagger with one leaf of glyphs on two lines and its text; the glyphs of link are a Link's.
func jointTagger(lines [2]string, link string) *tagger {
	tag := &tagger{painted: map[int][]paintedGlyph{}, binding: &binding{leafOf: map[glyphRef]string{}}, builder: &builder{}}
	for line, text := range lines {
		for at, r := range text {
			ref := glyphRef{1, len(tag.painted[1])}
			tag.painted[1] = append(tag.painted[1], paintedGlyph{text: string(r), baseline: [2]float64{float64(6 * at), float64(12 * line)}, advance: 5})
			tag.binding.leafOf[ref] = "p"
			if strings.ContainsRune(link, r) {
				tag.binding.leafOf[ref] = "p#a0"
			}
		}
	}
	return tag
}

func TestJointsOfALeaf(t *testing.T) {
	tag := jointTagger([2]string{"see7iden-", "ticallywell-"}, "7")
	found := map[glyphRef]joint{}
	tag.leafJoints(tag.textGlyphs()["p"], readingTexts([]piece{{leaf: "p", kind: pieceText, text: "see 7 identically well-"}})["p"], found)
	for index, want := range map[int]joint{2: {after: true}, 4: {before: 1}, 8: {soft: true}, 15: {after: true}} {
		if got := found[glyphRef{1, index}]; got != want {
			t.Errorf("glyph %d: %+v, want %+v", index, got, want)
		}
	}
	if len(found) != 4 {
		t.Errorf("joints %v", found)
	}
}

// TestJointsWithoutAModel: glyphs the model does not have take the layout's spaces and line ends.
func TestJointsWithoutAModel(t *testing.T) {
	tag := jointTagger([2]string{"xyz", "uv"}, "")
	tag.painted[1][0].spaced = true
	found := map[glyphRef]joint{}
	tag.leafJoints(tag.textGlyphs()["p"], &readingText{}, found)
	if len(found) != 2 || !found[glyphRef{1, 0}].after || !found[glyphRef{1, 2}].after {
		t.Errorf("joints %v", found)
	}
}

func TestSpacesAreWrittenInTheShowOperator(t *testing.T) {
	joints := map[int]joint{0: {before: 1}, 1: {after: true}, 2: {soft: true}}
	tags := &pageTags{leafOf: func(int) string { return "p" }, roleOf: func(string) string { return "P" },
		reading: map[string]pdffonts.Reading{"5 0 R": {Space: []byte{' '}, Soft: map[int][]byte{'-': {0xAD}}}},
		jointOf: func(ordinal int) joint { return joints[ordinal] }}
	entry := item{kind: kindShow, count: 4, font: "5 0 R", text: textState{size: 10, scale: 1}, elements: []element{
		{codes: [][]byte{{'a'}, {'b'}}}, {raw: []byte("-333")}, {codes: [][]byte{{'-'}, {'d'}}}}}
	e := &emitter{tags: tags}
	e.show(entry)
	if got, want := e.out.String(), "/P <</MCID 0>> BDC\n[( ab ) -333 (\\255d)] TJ\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	entry.text.charSpace = 0.5
	e = &emitter{tags: tags}
	e.show(entry)
	if got, want := e.out.String(), "/P <</MCID 0>> BDC\n[( ) 50 (ab ) 50 -333 (\\255d)] TJ\n"; got != want {
		t.Errorf("with character spacing %q, want %q", got, want)
	}
}

// TestPiecesPrintedApart: a page number after a contents title, and not the comma after a name or a word in small capitals.
func TestPiecesPrintedApart(t *testing.T) {
	text := func(s string) piece { return piece{leaf: "p", kind: pieceText, text: s} }
	for want, pieces := range map[int][]piece{2: {text("abc"), text("12")}, -1: {text("abc"), text(",d")}} {
		tag := jointTagger([2]string{pieces[0].text + pieces[1].text, ""}, "")
		for at := 3; at < len(tag.painted[1]); at++ {
			tag.painted[1][at].baseline[0] += 200
		}
		found := map[glyphRef]joint{}
		tag.leafJoints(tag.textGlyphs()["p"], readingTexts(pieces)["p"], found)
		if len(found) > 1 || found[glyphRef{1, 2}].after != (want == 2) {
			t.Errorf("%v: joints %v", pieces, found)
		}
	}
	tag := jointTagger([2]string{"INTRO", ""}, "")
	found := map[glyphRef]joint{}
	if tag.leafJoints(tag.textGlyphs()["p"], readingTexts([]piece{text("I"), text("NTRO")})["p"], found); len(found) != 0 {
		t.Errorf("small capitals: joints %v", found)
	}
}

// TestPlacedAnewInAListing: what a listing prints left of its last glyph, or columns behind it, is another word; the
// columns of its characters, and a line broken inside a word, are not.
func TestPlacedAnewInAListing(t *testing.T) {
	for _, test := range []struct {
		x, y float64
		want bool
	}{{16, 100, false}, {19, 100, false}, {60, 100, true}, {-20, 100, true}, {-20, 110, false}} {
		tag := &tagger{painted: map[int][]paintedGlyph{1: {
			{text: "a", baseline: [2]float64{10, 100}, advance: 5}, {text: "b", baseline: [2]float64{test.x, test.y}, advance: 5}}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "c", {1, 1}: "c"}},
			builder: &builder{leaves: map[string]*selem{"c": {role: "Code", leaf: "c"}}}}
		found := map[glyphRef]joint{}
		tag.leafJoints(tag.textGlyphs()["c"], readingTexts([]piece{{leaf: "c", kind: pieceText, text: "ab"}})["c"], found)
		if got := found[glyphRef{1, 0}].after; got != test.want {
			t.Errorf("at %v, %v: apart %t", test.x, test.y, got)
		}
	}
}

// TestOnlyAPictureBetween: a word is marked as one behind a picture when nothing else, a formula for one, stands between it
// and the text before.
func TestOnlyAPictureBetween(t *testing.T) {
	text := func(s string) piece { return piece{leaf: "p", kind: pieceText, text: s} }
	formula, icon := piece{leaf: "f", kind: pieceMath}, piece{leaf: "i", kind: pieceImage}
	for name, test := range map[string]struct {
		between []piece
		want    bool
	}{
		"icon":              {[]piece{icon}, true},
		"icons":             {[]piece{icon, text(" "), icon}, true},
		"formula, icon":     {[]piece{formula, text(" "), icon, text(" ")}, false},
		"icon, formula":     {[]piece{icon, formula}, false},
		"icon, text before": {[]piece{icon, text("x"), formula}, false},
	} {
		pieces := append(append([]piece{text("a")}, test.between...), text("b"))
		if got := readingTexts(pieces)["p"].pictured; got[len(got)-1] != test.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// TestPunctuationClosesUp: no space is written before a comma that the page prints right behind the glyph, whatever the
// document has there; a comma that stands apart, and a word, keep it.
func TestPunctuationClosesUp(t *testing.T) {
	for _, test := range []struct {
		next string
		x    float64
		want bool
	}{{",", 14, false}, {",", 15, false}, {",", 18, true}, {"b", 15, true}} {
		tag := &tagger{painted: map[int][]paintedGlyph{1: {
			{text: "∗", baseline: [2]float64{10, 96}, advance: 5}, {text: test.next, baseline: [2]float64{test.x, 100}, advance: 5}}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "p", {1, 1}: "p"}}, builder: newBuilder(&document{})}
		found := map[glyphRef]joint{}
		tag.leafJoints(tag.textGlyphs()["p"], readingTexts([]piece{{leaf: "p", kind: pieceText, text: "∗ " + test.next}})["p"], found)
		if got := found[glyphRef{1, 0}].after; got != test.want {
			t.Errorf("%q at %v: apart %t", test.next, test.x, got)
		}
	}
}

// TestSpaceBeforeAFormulaStaysThere: the space after a citation's name stands before the formula that follows ("Lee et al."
// with its "et al" in math), though the name is a link's text, whose spaces go before the next glyph otherwise.
func TestSpaceBeforeAFormulaStaysThere(t *testing.T) {
	text := func(s string) piece { return piece{leaf: "p", kind: pieceText, text: s} }
	glyph := func(s string, x float64) paintedGlyph {
		return paintedGlyph{text: s, baseline: [2]float64{x, 100}, advance: 5}
	}
	for _, test := range []struct {
		pieces      []piece
		name, point joint
	}{
		{[]piece{text("a"), text(" "), {leaf: "f", kind: pieceMath}, text("b")}, joint{after: true}, joint{}},
		{[]piece{text("a"), text(" "), text("b")}, joint{}, joint{before: 1}},
		{[]piece{text("a"), {leaf: "f", kind: pieceMath}, text(" "), text("b")}, joint{}, joint{before: 1}},
	} {
		tag := &tagger{painted: map[int][]paintedGlyph{1: {glyph("a", 10), glyph("b", 40)}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: linkLeaf("p", 0), {1, 1}: "p"}}, builder: newBuilder(&document{})}
		found := map[glyphRef]joint{}
		tag.leafJoints(tag.textGlyphs()["p"], readingTexts(test.pieces)["p"], found)
		if name, point := found[glyphRef{1, 0}], found[glyphRef{1, 1}]; name != test.name || point != test.point {
			t.Errorf("%v: %+v, %+v", test.pieces, name, point)
		}
	}
}

// TestNoSpaceAcrossAFormula: what stands between two pieces of text with a formula between them is the formula, not a
// space ("{NSDI} 20" of papers4/1086, whose braces are formulas).
func TestNoSpaceAcrossAFormula(t *testing.T) {
	text := func(s string) piece { return piece{leaf: "p", kind: pieceText, text: s} }
	for _, test := range []struct {
		pieces []piece
		want   bool
	}{
		{[]piece{text("a"), text("b")}, true},
		{[]piece{text("a"), {leaf: "f", kind: pieceMath}, text("b")}, false},
	} {
		tag := &tagger{painted: map[int][]paintedGlyph{1: {
			{text: "a", baseline: [2]float64{10, 100}, advance: 5}, {text: "b", baseline: [2]float64{40, 100}, advance: 5}}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "p", {1, 1}: "p"}}, builder: newBuilder(&document{})}
		found := map[glyphRef]joint{}
		tag.leafJoints(tag.textGlyphs()["p"], readingTexts(test.pieces)["p"], found)
		if got := found[glyphRef{1, 0}].after; got != test.want {
			t.Errorf("%v: apart %t", test.pieces, got)
		}
	}
}

// TestACircleBelongsToItsDigit: the circle of \textcircled, painted after its digit from left of it, is one character with
// it, and the space of the text comes after both.
func TestACircleBelongsToItsDigit(t *testing.T) {
	for text, want := range map[string]joint{"① b": {after: true}, "①b": {}} {
		tag := &tagger{painted: map[int][]paintedGlyph{1: {
			{text: "1", baseline: [2]float64{12, 100}, advance: 5}, {text: "\u20dd", baseline: [2]float64{9, 100}, advance: 10},
			{text: "b", baseline: [2]float64{19, 100}, advance: 5}}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "p", {1, 1}: "p", {1, 2}: "p"}}, builder: newBuilder(&document{})}
		found := map[glyphRef]joint{}
		tag.leafJoints(tag.textGlyphs()["p"], readingTexts([]piece{{leaf: "p", kind: pieceText, text: text}})["p"], found)
		if digit, circle := found[glyphRef{1, 0}], found[glyphRef{1, 1}]; digit != (joint{}) || circle != want {
			t.Errorf("%q: %+v, %+v", text, digit, circle)
		}
	}
}

// TestAnAccentStaysWithItsLetter: an accent painted before a letter that begins left of it ends no line, so no space
// stands between them; a glyph of the next line there does.
func TestAnAccentStaysWithItsLetter(t *testing.T) {
	for y, want := range map[float64]bool{100.2: false, 112: true} {
		tag := &tagger{painted: map[int][]paintedGlyph{1: {
			{text: "`", baseline: [2]float64{15.4, 100}, advance: 3.3}, {text: "a", baseline: [2]float64{14.3, y}, advance: 5.5}}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "p", {1, 1}: "p"}}, builder: newBuilder(&document{})}
		found := map[glyphRef]joint{}
		tag.leafJoints(tag.textGlyphs()["p"], readingTexts([]piece{{leaf: "p", kind: pieceText, text: "à"}})["p"], found)
		if got := found[glyphRef{1, 0}].after; got != want {
			t.Errorf("the letter at %v: apart %t", y, got)
		}
	}
}

// TestAMarkAfterAPicture: the mark after an author's icon is a word of its own, the comma after it belongs to the name, and
// so does what stands as close as if there were no picture.
func TestAMarkAfterAPicture(t *testing.T) {
	text := func(s string) piece { return piece{leaf: "p", kind: pieceText, text: s} }
	for _, test := range []struct {
		next string
		x    float64
		want bool
	}{{"1", 21, true}, {",", 21, false}, {"1", 15.5, false}} {
		tag := &tagger{painted: map[int][]paintedGlyph{1: {
			{text: "a", baseline: [2]float64{10, 100}, advance: 5}, {text: test.next, baseline: [2]float64{test.x, 96}, advance: 4}}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "p", {1, 1}: "p"}}, builder: newBuilder(&document{})}
		found := map[glyphRef]joint{}
		tag.leafJoints(tag.textGlyphs()["p"], readingTexts([]piece{text("a"), {leaf: "i", kind: pieceImage}, text(test.next)})["p"], found)
		if got := found[glyphRef{1, 0}].after; got != test.want {
			t.Errorf("%q at %v: apart %t", test.next, test.x, got)
		}
	}
}

// TestPunctuationClosesUpToAFormula: the space that the document has between a formula and a comma is not written where the
// comma is printed right behind the formula.
func TestPunctuationClosesUpToAFormula(t *testing.T) {
	for x, want := range map[float64]int{15: 0, 18: 1} {
		tag := &tagger{painted: map[int][]paintedGlyph{1: {
			{text: "B", baseline: [2]float64{10, 100}, advance: 5}, {text: ",", baseline: [2]float64{x, 100}, advance: 2}}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "f", {1, 1}: "p"}}, builder: newBuilder(&document{})}
		found := map[glyphRef]joint{}
		tag.leafJoints(tag.textGlyphs()["p"], readingTexts([]piece{{leaf: "f", kind: pieceMath}, {leaf: "p", kind: pieceText, text: " ,"}})["p"], found)
		if got := found[glyphRef{1, 1}].before; got != want {
			t.Errorf("the comma at %v: %d spaces", x, got)
		}
	}
}

// TestTheSpaceBeforeAnInnerLink: the space before the number of a theorem in a line of the contents is the line's, not the
// number's, whose link is part of the line's; the one after the line is the paragraph's.
func TestTheSpaceBeforeAnInnerLink(t *testing.T) {
	tag := jointTagger([2]string{"see4x", ""}, "")
	for index, leaf := range []string{"p#a0", "p#a0", "p#a0", "p#a0#a0", "p"} {
		tag.binding.leafOf[glyphRef{1, index}] = leaf
	}
	found := map[glyphRef]joint{}
	tag.leafJoints(tag.textGlyphs()["p"], readingTexts([]piece{{leaf: "p", kind: pieceText, text: "see 4 x"}})["p"], found)
	want := map[glyphRef]joint{{1, 2}: {after: true}, {1, 4}: {before: 1}}
	if !maps.Equal(found, want) {
		t.Errorf("joints %v, want %v", found, want)
	}
}

// TestATypedMark: the raised mark that begins a note is a word of its own though its author typed it; one in a paragraph, or
// on the line of the text, stands as close as it is printed.
func TestATypedMark(t *testing.T) {
	for _, test := range []struct {
		noted bool
		y     float64
		want  bool
	}{{true, 103, true}, {true, 100, false}, {false, 103, false}} {
		tag := &tagger{painted: map[int][]paintedGlyph{1: {
			{text: "1", baseline: [2]float64{10, 100}, advance: 3}, {text: "M", baseline: [2]float64{13.5, test.y}, advance: 7}}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "p", {1, 1}: "p"}}, builder: newBuilder(&document{})}
		if test.noted {
			tag.noted = map[string]*selem{"p": {role: "FENote"}}
		}
		found := map[glyphRef]joint{}
		text := readingTexts([]piece{{leaf: "p", kind: pieceText, text: "1"}, {leaf: "p", kind: pieceText, text: "M"}})["p"]
		if tag.leafJoints(tag.textGlyphs()["p"], text, found); found[glyphRef{1, 0}].after != test.want {
			t.Errorf("%+v: joints %v", test, found)
		}
	}
}

// TestAFormulaInAListing: a formula between two characters of a line of code is no gap between them ("while($d$)").
func TestAFormulaInAListing(t *testing.T) {
	text := func(s string) piece { return piece{leaf: "c", kind: pieceText, text: s} }
	for want, pieces := range map[bool][]piece{true: {text("("), text(")")}, false: {text("("), {leaf: "f", kind: pieceMath}, text(")")}} {
		tag := &tagger{painted: map[int][]paintedGlyph{1: {
			{text: "(", baseline: [2]float64{10, 100}, advance: 5}, {text: ")", baseline: [2]float64{60, 100}, advance: 5}}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "c", {1, 1}: "c"}},
			builder: &builder{leaves: map[string]*selem{"c": {role: "Code", leaf: "c"}}}}
		found := map[glyphRef]joint{}
		if tag.leafJoints(tag.textGlyphs()["c"], readingTexts(pieces)["c"], found); found[glyphRef{1, 0}].after != want {
			t.Errorf("%v: joints %v", pieces, found)
		}
	}
}
