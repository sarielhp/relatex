package cli

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/browser"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/pageverify"
)

// The reader of the drawn formulas against pixels: each element of class pixel is painted alone, black on
// white, and the box of its ink is what the reader must give. Nothing of the reader is used for the pixels.

const aloneScript = `(() => {
  const css = new CSSStyleSheet();
  css.replaceSync(` + "`" + `:not(.alone) { color: transparent !important; background: none !important; border-color: transparent !important; }
    .alone { color: #000 !important; } html { background: #fff !important; }` + "`" + `);
  document.adoptedStyleSheets = [css];
  window.alone = index => {
    document.querySelectorAll('.alone').forEach(one => one.classList.remove('alone'));
    const element = document.querySelectorAll('.pixel')[index], box = element.getBoundingClientRect();
    element.classList.add('alone');
    return JSON.stringify([Math.floor(box.left + scrollX) - 20, Math.floor(box.top + scrollY) - 20, Math.ceil(box.width) + 40, Math.ceil(box.height) + 40]);
  };
  window.ink = async png => {
    const picture = await createImageBitmap(new Blob([Uint8Array.from(atob(png), letter => letter.charCodeAt(0))]));
    const pen = new OffscreenCanvas(picture.width, picture.height).getContext('2d'), seen = [1e9, 1e9, -1, -1];
    pen.drawImage(picture, 0, 0);
    pen.getImageData(0, 0, picture.width, picture.height).data.forEach((value, at) => {
      if (at % 4 || value >= 128) return;
      const column = (at / 4) % picture.width, row = Math.floor(at / 4 / picture.width);
      seen[0] = Math.min(seen[0], column); seen[1] = Math.min(seen[1], row);
      seen[2] = Math.max(seen[2], column + 1); seen[3] = Math.max(seen[3], row + 1);
    });
    return JSON.stringify(seen);
  };
  return document.querySelectorAll('.pixel').length;
})()`

const pictureZoom = 8

// needsBrowser skips a test that starts a browser in the short run, and where RELATEX_CHROMIUM or the system has none.
func needsBrowser(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("starts local Chromium; runs in full gate")
	}
	if _, err := exec.LookPath(cmp.Or(os.Getenv("RELATEX_CHROMIUM"), browser.DefaultBrowser())); err != nil {
		t.Skip("no Chromium")
	}
}

// needsBrowserAndFont skips a test that draws formulas in a browser with TeX Live's font where one of them is missing, as on
// the public repository's machine.
func needsBrowserAndFont(t *testing.T) {
	t.Helper()
	needsBrowser(t)
	if _, err := os.Stat(command.TeXLiveProgram("kpsewhich")); err != nil {
		t.Skip("no TeX Live")
	}
}

// drawnAndPixels reads a page of the formulas, and the ink of its elements of class pixel in their order as
// left, top, right and bottom.
func drawnAndPixels(t *testing.T, bodies []string) (map[string]pageverify.DrawnFormula, [][4]float64) {
	t.Helper()
	needsBrowserAndFont(t)
	t.Setenv(browser.EndpointVariable, "")
	font := strings.TrimSpace(command.Capture(command.TeXLiveProgram("kpsewhich"), "latinmodern-math.otf"))
	face := func(name string) string {
		data, err := os.ReadFile("../../../lib/relatex/fonts/math-accents/" + name + ".otf")
		if err != nil {
			t.Fatal(err)
		}
		return "@font-face { font-family: " + name + "; src: url('data:font/otf;base64," + base64.StdEncoding.EncodeToString(data) + "'); }"
	}
	page := "<!DOCTYPE html><meta charset=utf-8><style>" + face("math-accents") + face("math-accents-narrow") +
		`body { margin: 40px; } math { font-family: "Latin Modern Math", math; }` +
		` .line { font-family: math-accents; } .narrow { font-family: math-accents-narrow; }</style><main>` + strings.Join(bodies, "") + "</main>"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	var ink [][4]float64
	texts, _, err := browser.Inspect(root, font,
		browser.Step{Prepare: func(tab browser.Tab) error { return pageverify.PaintAccents(tab) }, Expression: pageverify.Expression()},
		browser.Step{Prepare: func(tab browser.Tab) (err error) { ink, err = pixelBoxes(tab); return err }, Expression: "'done'"})
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := pageverify.ReadDrawn(texts[0])
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]pageverify.DrawnFormula{}
	for _, one := range drawn {
		found[one.ID] = one
	}
	return found, ink
}

func pixelBoxes(tab browser.Tab) ([][4]float64, error) {
	count, err := tab.Evaluate(aloneScript)
	if err != nil {
		return nil, err
	}
	many, err := strconv.Atoi(fmt.Sprint(count))
	if err != nil {
		return nil, err
	}
	found := make([][4]float64, many)
	for index := range found {
		var clip [4]int
		// The picture is taken when the page has been painted with this element alone.
		alone := fmt.Sprintf("new Promise(done => { const clip = alone(%d); requestAnimationFrame(() => requestAnimationFrame(() => done(clip))); })", index)
		if err := evaluateJSON(tab, alone, &clip); err != nil {
			return nil, err
		}
		picture, err := tab.Picture(clip[0], clip[1], clip[2], clip[3], pictureZoom, true)
		if err != nil {
			return nil, err
		}
		var seen [4]float64
		if err := evaluateJSON(tab, "ink('"+picture+"')", &seen); err != nil {
			return nil, err
		}
		for side, value := range seen {
			found[index][side] = value/pictureZoom + float64(clip[side%2])
		}
	}
	return found, nil
}

func evaluateJSON(tab browser.Tab, expression string, into any) error {
	value, err := tab.Evaluate(expression)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(fmt.Sprint(value)), into)
}

func mathElement(id, body string) string {
	return "<p><math id='" + id + "'>" + body + "</math></p>"
}

// sameInk: print sets letters of the page's size half a pixel off at most, it puts their line on a whole one.
func sameInk(t *testing.T, ink, box [4]float64, what string, near float64) {
	t.Helper()
	for side, name := range []string{"left", "top", "right", "bottom"} {
		if math.Abs(ink[side]-box[side]) > near {
			t.Errorf("%s, %s: pixels %.2f, read %.2f", what, name, ink[side], box[side])
		}
	}
}

func signBox(sign pageverify.DrawnSign) [4]float64 {
	return [4]float64{sign.Left, sign.Top, sign.Right, sign.Bottom}
}

// The narrow font keeps an accent off its letter by a mark without ink.
func TestTheRoomUnderAnAccentIsThatOfThePixels(t *testing.T) {
	accents := []struct {
		letter, sign string
		free         bool
	}{{"1", "¯", true}, {"x", "¯", true}, {"f", "ˆ", true}, {"x", "˜", true}, {"ϕ", "˙", true}, {"a", "→", true},
		{"x", "¯", false}, {"1", "¯", false}, {"a", "¯", false}}
	var bodies []string
	for index, one := range accents {
		how := "stretchy='true' class='pixel line'"
		if one.free {
			how = "stretchy='false' class='pixel narrow'"
		}
		bodies = append(bodies, mathElement(fmt.Sprint("a", index),
			"<mover accent='true'><mi class='pixel'>"+one.letter+"</mi><mo "+how+">"+one.sign+"</mo></mover>"))
	}
	found, ink := drawnAndPixels(t, bodies)
	for index, one := range accents {
		signs := found[fmt.Sprint("a", index)].Signs
		if len(signs) != 2 {
			t.Fatalf("%s over %s: %d signs", one.sign, one.letter, len(signs))
		}
		over, base := signs[0], signs[1]
		letterInk, overInk := ink[2*index], ink[2*index+1]
		sameInk(t, overInk, signBox(over), one.sign+" over "+one.letter, 0.75)
		sameInk(t, letterInk, signBox(base), one.letter, 0.75)
		if got := base.Top-over.Bottom > 0.03*16; got != one.free {
			t.Errorf("%s over %s: free in the reading %v", one.sign, one.letter, got)
		}
		if read, seen := base.Top-over.Bottom, letterInk[1]-overInk[3]; math.Abs(read-seen) > 0.75 {
			t.Errorf("%s over %s: %.2f px free, in the pixels %.2f", one.sign, one.letter, read, seen)
		}
	}
}

func TestThePlacesOfAllSignsAreThoseOfThePixels(t *testing.T) {
	own := func(letter, name string) string { return "<" + name + " class='pixel'>" + letter + "</" + name + ">" }
	found, ink := drawnAndPixels(t, []string{
		mathElement("m0", "<msubsup>"+own("y", "mi")+own("i", "mi")+own("2", "mn")+"</msubsup>"),
		mathElement("m1", "<munder>"+own("X", "mi")+own("n", "mi")+"</munder>"),
		mathElement("m2", "<mfrac>"+own("g", "mi")+own("Q", "mi")+"</mfrac>"),
		mathElement("m3", "<mtable><mtr><mtd>"+own("p", "mi")+"</mtd></mtr><mtr><mtd>"+own("k", "mi")+"</mtd></mtr></mtable>"),
	})
	var signs []pageverify.DrawnSign
	for index := range 4 {
		signs = append(signs, found[fmt.Sprint("m", index)].Signs...)
	}
	if len(signs) != 9 || len(ink) != 9 {
		t.Fatalf("%d signs, %d pictures", len(signs), len(ink))
	}
	// The pictures are in the order of the source, the signs in that of print: each sign has its picture.
	for _, sign := range signs {
		nearest := slices.MinFunc(ink, func(one, other [4]float64) int {
			away := func(box [4]float64) float64 { return math.Hypot(box[0]-sign.Left, box[1]-sign.Top) }
			return int(math.Copysign(1, away(one)-away(other)))
		})
		sameInk(t, nearest, signBox(sign), sign.Text, 0.75)
	}
}

func TestThePlacesOfLinesAreThoseOfThePixels(t *testing.T) {
	var grounds []string
	for _, side := range []string{"left 0 top 0/100% 1px", "left 0 bottom 0/100% 1px", "left 0 top 0/1px 100%", "right 0 top 0/1px 100%"} {
		grounds = append(grounds, "linear-gradient(currentColor,currentColor) "+side+" no-repeat")
	}
	found, ink := drawnAndPixels(t, []string{
		mathElement("fraction", "<mfrac class='pixel'><mi>a</mi><mi>b</mi></mfrac>"),
		mathElement("border", "<mpadded class='pixel' style='border:1px solid'><mi>a</mi></mpadded>"),
		mathElement("ground", "<mpadded class='pixel' style='background:"+strings.Join(grounds, ",")+
			"'><mspace width='30px' height='20px'/></mpadded>"),
	})
	for index, id := range []string{"fraction", "border", "ground"} {
		lines := found[id].Lines
		if len(lines) == 0 {
			t.Fatalf("%s has no line", id)
		}
		box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		for _, line := range lines {
			box = [4]float64{min(box[0], line.Left), min(box[1], line.Top), max(box[2], line.Right), max(box[3], line.Bottom)}
		}
		sameInk(t, ink[index], box, id, 1)
	}
}

// The line of a fraction is not halfway between its parts, nor that of a root at the top of its box: over a root there is room
// (papers4/1095), and in a display the parts stand further from the line. The pixels are those of the page as it is, whose lines and boxes are on
// whole ones; what is read is the line's own place.
func TestTheLinesOfFractionsAndRootsStandWhereTheyArePainted(t *testing.T) {
	const root = "<msqrt><mi>cos</mi><mi>t</mi></msqrt>"
	bodies := map[string]string{
		"a root below":  "<mfrac class='pixel'><mrow><mi>d</mi><mi>t</mi></mrow>" + root + "</mfrac>",
		"a root above":  "<mfrac class='pixel'>" + root + "<mi>b</mi></mfrac>",
		"a high part":   "<mfrac class='pixel'><mi>a</mi><mspace width='20px' height='60px'/></mfrac>",
		"a root":        strings.Replace(root, "msqrt", "msqrt class='pixel'", 1),
		"a cube root":   "<mroot class='pixel'><mi>b</mi><mn>3</mn></mroot>",
		"a larger root": strings.Replace(root, "msqrt", "msqrt class='pixel' style='font-size:200%'", 1),
	}
	for name, body := range bodies {
		for _, style := range []string{"false", "true"} {
			found, ink := drawnAndPixels(t, []string{"<p><math id='m' displaystyle='" + style + "'>" + body + "</math></p>"})
			kind := "root"
			if strings.HasPrefix(body, "<mfrac") {
				kind = "fraction"
			}
			at := slices.IndexFunc(found["m"].Lines, func(line pageverify.DrawnLine) bool { return line.Kind == kind })
			if at < 0 {
				t.Errorf("%s: no line", name)
				continue
			}
			if line := found["m"].Lines[at]; math.Abs(line.Top-ink[0][1]) > 1.3 || math.Abs(line.Right-ink[0][2]) > 1 {
				t.Errorf("%s, display %s: pixels from %.2f to the right end %.2f, read %.2f and %.2f", name, style, ink[0][1], ink[0][2], line.Top, line.Right)
			}
		}
	}
}

// The room under the line of a root does not depend on where the page's pixels fall (papers4/1095).
func TestTheRoomUnderTheLineOfARootAnywhereOnAPage(t *testing.T) {
	var rooms []float64
	for step := range 8 {
		over := fmt.Sprintf("<p style='margin:0;height:%.3fpx'></p>", 20+float64(step)/8)
		formula := drawnOf(t, over+mathElement("m", "<msqrt><mi>u</mi><mo stretchy='false'>)</mo></msqrt>"))["m"]
		if len(formula.Lines) != 1 || len(formula.Signs) != 3 {
			t.Fatalf("read %+v", formula)
		}
		rooms = append(rooms, (formula.Signs[2].Top-formula.Lines[0].Bottom)/16)
	}
	if least, most := slices.Min(rooms), slices.Max(rooms); least < 0.02 || most > 0.05 || most-least > 0.02 {
		t.Errorf("room under the line in em, an eighth of a pixel further down each time: %.3f", rooms)
	}
}

// The reading leaves the page as it is. A rule for the text of a style attribute (html's rooms after a root under an integral) no longer held
// when a colour was written into that attribute: the formula moved while it was read, and the lines of its smallest fractions came to stand
// beside other signs (papers3/0563).
func TestReadingALineMovesNothing(t *testing.T) {
	const body = "<style>.room > * { --after-root: 0em; } [style*='--after-integral'] { --after-root: -0.9em; }</style>"
	fraction := func(over string) string { return "<mfrac><mi>" + over + "</mi><mn>2</mn></mfrac>" }
	formula := "<msubsup class='room'><mo>∫</mo><msqrt style='margin-inline-end:var(--after-integral);margin-inline-end:var(--after-root)'><mfrac><mrow>" +
		"<mo>(</mo>" + fraction("l") + "<mo>+</mo>" + fraction("1") + "<mo>)</mo></mrow><mi>π</mi></mfrac></msqrt><mi>∞</mi></msubsup><mi>d</mi>"
	found := drawnOf(t, body+"<div style='text-align:center'>"+mathElement("m", formula)+"</div>")["m"]
	signs := func(text string) (all []pageverify.DrawnSign) {
		for _, sign := range found.Signs {
			if sign.Text == text {
				all = append(all, sign)
			}
		}
		return all
	}
	var small []pageverify.DrawnLine
	for _, line := range found.Lines {
		if line.Kind == "fraction" && line.Right-line.Left < 12 {
			small = append(small, line)
		}
	}
	twos := signs("2")
	if len(twos) != 2 || len(small) != 2 {
		t.Fatalf("read %d signs 2 and %d small lines: %+v", len(twos), len(small), found.Lines)
	}
	for index, two := range twos {
		if line := small[index]; line.Left > two.Left+0.5 || line.Right < two.Right-0.5 {
			t.Errorf("fraction %d: the line from %.2f to %.2f, its 2 from %.2f to %.2f", index+1, line.Left, line.Right, two.Left, two.Right)
		}
	}
	// The sign after the limits stands over the end of the root, as the page has it.
	if after, root := signs("𝑑"), found.Lines[slices.IndexFunc(found.Lines, func(line pageverify.DrawnLine) bool { return line.Kind == "root" })]; len(after) != 1 || after[0].Left > root.Right {
		t.Errorf("the root ends at %.2f, the sign after it stands at %+v", root.Right, after)
	}
}

func drawnOf(t *testing.T, bodies ...string) map[string]pageverify.DrawnFormula {
	t.Helper()
	found, _ := drawnAndPixels(t, bodies)
	return found
}

func signsText(formula pageverify.DrawnFormula) string {
	var text strings.Builder
	for _, sign := range formula.Signs {
		text.WriteString(sign.Text)
	}
	return text.String()
}

func TestSignsComeInTheOrderOfPrint(t *testing.T) {
	found := drawnOf(t,
		mathElement("scripts", "<msubsup><mi>x</mi><mn>1</mn><mn>2</mn></msubsup>"),
		mathElement("limits", `<munderover><mo movablelimits="false">∑</mo><mi>i</mi><mi>n</mi></munderover>`),
		mathElement("hidden", `<mi>a</mi><mphantom><mi>b</mi></mphantom><mi style="color:transparent">c</mi><mi>d</mi>`))
	for id, want := range map[string]string{"scripts": "𝑥21", "limits": "𝑛∑𝑖", "hidden": "𝑎𝑑"} {
		if got := signsText(found[id]); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
	signs := found["scripts"].Signs
	if len(signs) == 3 && signs[1].Line >= signs[2].Line {
		t.Errorf("the upper script is not first: %+v", signs)
	}
}

func TestTheLinesOfAFractionARootAndAFrame(t *testing.T) {
	var grounds []string
	for _, side := range []string{"left 0 top 0/100% 1px", "left 0 bottom 0/100% 1px", "left 0 top 0/1px 100%", "right 0 top 0/1px 100%"} {
		grounds = append(grounds, "linear-gradient(currentColor,currentColor) "+side+" no-repeat")
	}
	found := drawnOf(t,
		mathElement("fraction", "<mfrac><mi>a</mi><mi>b</mi></mfrac>"),
		mathElement("none", `<mfrac linethickness="0"><mi>a</mi><mi>b</mi></mfrac>`),
		mathElement("root", "<msqrt><mi>a</mi></msqrt>"),
		mathElement("border", `<mpadded style="border:1px solid"><mi>a</mi></mpadded>`),
		mathElement("ground", "<mpadded style='background:"+strings.Join(grounds, ",")+
			"'><mspace width='30px' height='20px'/><mi>a</mi></mpadded>"))
	for id, want := range map[string]int{"fraction": 1, "none": 0, "root": 1, "border": 4, "ground": 4} {
		if got := len(found[id].Lines); got != want {
			t.Errorf("%s: %d lines, want %d", id, got, want)
		}
	}
}

// Chromium paints a stretched brace within the box of the plain sign, unless a shadow makes the box larger.
func TestABraceIsAsLongAsItIsPainted(t *testing.T) {
	brace := `<munder><mrow><mi>a</mi><mo>+</mo><mi>b</mi><mo>+</mo><mi>c</mi></mrow><mo stretchy="true">⏟</mo></munder>`
	found := drawnOf(t, mathElement("cut", brace),
		"<div style='all:initial'></div><style>.whole mo { box-shadow: 0 0 0 60em transparent; }</style><div class='whole'>"+
			mathElement("whole", brace)+"</div>")
	length := func(id string) float64 {
		signs := found[id].Signs
		return signs[len(signs)-1].Right - signs[len(signs)-1].Left
	}
	if length("whole") <= 2*length("cut") {
		t.Errorf("whole %v, cut %v", length("whole"), length("cut"))
	}
}

// Its box says one em of an arrow with a label, however long the browser paints it (papers3/0655).
func TestAnArrowWithALabelIsAsLongAsItIsPainted(t *testing.T) {
	arrow := func(style string) string {
		return "<mi>x</mi><mover><mo stretchy='true' style='" + style + "'>→</mo><mtext>a long label over it</mtext></mover><mi>y</mi>"
	}
	found := drawnOf(t, mathElement("long", arrow("")), mathElement("cut", arrow("clip-path:inset(0)")))
	length := func(id string) float64 {
		signs := found[id].Signs
		index := slices.IndexFunc(signs, func(sign pageverify.DrawnSign) bool { return sign.Text == "→" })
		if index < 0 {
			t.Fatalf("no arrow in %+v", signs)
		}
		return (signs[index].Right - signs[index].Left) / signs[index].Size
	}
	if length("long") < 4 || length("cut") > 1.2 {
		t.Errorf("%v em, and %v em when it is cut off at its box", length("long"), length("cut"))
	}
}

// It stands where it is painted too: its text box is a third of an em lower (books/0007, arrows beside letters of Palatino).
func TestAnArrowWithALabelStandsWhereItIsPainted(t *testing.T) {
	drawn, ink := drawnAndPixels(t, []string{mathElement("arrow", "<mi>C</mi><mover><mo class='pixel' lspace='0' rspace='0' stretchy='true'>→</mo><mrow><mspace width='2.5em'/></mrow></mover><mi>B</mi>")})
	for _, sign := range drawn["arrow"].Signs {
		if sign.Text == "→" {
			sameInk(t, ink[0], signBox(sign), "arrow", 0.6)
			return
		}
	}
	t.Fatal("no arrow")
}

// Its box says nothing of a stretched accent: the ink is read from the painted page.
func TestAStretchedAccentIsWhereItsInkIs(t *testing.T) {
	over := func(style, base string) string {
		return "<mover accent='true'><mrow>" + base + "</mrow><mo stretchy='true' style='" + style + "'>^</mo></mover>"
	}
	wide := "<mi>a</mi><mo>+</mo><mi>b</mi>"
	found := drawnOf(t, mathElement("seen", over("", wide)), mathElement("none", over("clip-path:inset(0 0 100% 0)", wide)),
		mathElement("aside", "<mspace width='60px'/>"+over("position:relative;left:-20px", "<mi>a</mi>")))
	for id, want := range map[string]string{"seen": "^𝑎+𝑏", "none": "𝑎+𝑏", "aside": "^𝑎"} {
		if got := signsText(found[id]); got != want {
			t.Fatalf("%s: %q, want %q", id, got, want)
		}
	}
	seen, aside := found["seen"].Signs, found["aside"].Signs
	if seen[0].Right > seen[len(seen)-1].Right+3 || aside[0].Right >= aside[1].Left {
		t.Errorf("accents at %+v and %+v", seen[0], aside[0])
	}
}

// A line of the page's accent font has the box of its shortest sign, and is painted beyond it.
func TestALineOverSignsIsAsLongAsItIsPainted(t *testing.T) {
	line := "<mover accent='true'><mrow><mi>a</mi><mo>+</mo><mi>b</mi><mo>+</mo><mi>c</mi></mrow>" +
		"<mo stretchy='true' class='line' style='margin-bottom:0.13em'>‾</mo></mover>"
	signs := drawnOf(t, "<style>.whole mo { box-shadow: 0 0 0 60em transparent; }</style><div class='whole'>"+
		mathElement("whole", line)+"</div>")["whole"].Signs
	index := slices.IndexFunc(signs, func(sign pageverify.DrawnSign) bool { return sign.Bar })
	if index < 0 || signs[index].Box == nil {
		t.Fatalf("no bar in %+v", signs)
	}
	if bar := signs[index].Box; bar.Left >= signs[1].Right || bar.Right <= signs[len(signs)-1].Left {
		t.Errorf("the bar is %+v, over %+v", bar, signs)
	}
}

func TestTheBoxThatCutsAFormulaOff(t *testing.T) {
	box := func(id, more string) string {
		return "<div style='width:50px;overflow:auto' tabindex='0'><p><math id='" + id + "' " + more +
			"><mspace width='99px'/><mi>a</mi></math></p></div>"
	}
	found := drawnOf(t, box("display", "display='block'"), box("cell", ""), mathElement("free", "<mi>a</mi>"))
	if view := found["display"].View; view == nil || !view.Scrolls {
		t.Errorf("display: %+v", view)
	}
	if cell := found["cell"]; cell.View == nil || cell.View.Scrolls || !cell.View.Small || cell.View.Right >= cell.Signs[0].Right {
		t.Errorf("cell: %+v", cell.View)
	}
	if found["free"].View != nil {
		t.Errorf("free: %+v", found["free"].View)
	}
}

func TestTheMarksOfNotesBesideAFormula(t *testing.T) {
	mark := `<span data-kind="note_reference"><sup>3</sup></span>`
	found := drawnOf(t, `<div class="display_math">`+mathElement("display", "<mi>a</mi>")+mark+`</div>`,
		`<p><span data-kind="math">`+`<math id="text"><mi>a</mi></math>`+`</span>`+mark+`</p>`,
		`<p><span data-kind="math">`+`<math id="alone"><mi>a</mi></math>`+`</span> and`+mark+`</p>`)
	for id, want := range map[string]int{"display": 1, "text": 1, "alone": 0} {
		if got := found[id].Marks; len(got) != want {
			t.Errorf("%s: %q", id, got)
		}
	}
}

func TestTheNumberOfADisplayIsItsLabel(t *testing.T) {
	row := `<mtable><mtr><mtd intent=":equation-label"><mtext>(3)</mtext></mtd><mtd><mi>a</mi></mtd></mtr></mtable>`
	signs := drawnOf(t, mathElement("row", row))["row"].Signs
	var got []string
	for _, sign := range signs {
		got = append(got, fmt.Sprint(sign.Text, " ", sign.Label))
	}
	if want := []string{"𝑎 false", "( true", "3 true", ") true"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

// Six lines on one line of text and one under the first of them: the accents are painted in colours that none of
// its neighbours has, so none is read as a part of another.
func TestLinesCloseToEachOtherAreToldApart(t *testing.T) {
	under := `<munder><mi>n</mi><mo stretchy="true" class="line pixel">_</mo></munder>`
	found, ink := drawnAndPixels(t, []string{"<p><math id='one'>" + strings.Repeat(under, 6) + "</math><br><math id='two'>" + under + "</math></p>"})
	var bars []pageverify.DrawnLine
	for _, id := range []string{"one", "two"} {
		for _, sign := range found[id].Signs {
			if sign.Bar && sign.Box != nil {
				bars = append(bars, *sign.Box)
			}
		}
	}
	if len(bars) != 7 || len(ink) != 7 {
		t.Fatalf("%d bars, %d pictures", len(bars), len(ink))
	}
	for index, bar := range bars {
		sameInk(t, ink[index], [4]float64{bar.Left, bar.Top, bar.Right, bar.Bottom}, fmt.Sprint("bar ", index), 1.5)
	}
}
