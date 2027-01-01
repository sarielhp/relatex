package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/browser"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/pageverify/pagetext"
)

// Faults planted in a page: each way of not showing a printed word, a word shown twice and two paragraphs
// exchanged are found, and the page without a fault is clean.

const (
	firstParagraph  = "The first paragraph says one thing about graphs and their edges."
	secondParagraph = "The second paragraph proves another claim about trees."
	plantedStyle    = `<style>body{margin:0;background:#fff;font:16px/20px serif}` +
		`.cover{position:relative;left:0;margin-top:-36px;height:36px;background:#fff}` +
		`.cut{display:inline-block;width:2em;overflow:hidden;white-space:nowrap;vertical-align:bottom}</style>`
)

// besideCell sets a word in a cell narrower than it, beside another cell of this style.
func besideCell(style string) string {
	return `<span style="display:inline-block;width:4px;white-space:nowrap">thing</span>` +
		`<span style="position:relative;display:inline-block;vertical-align:bottom;width:60px;height:20px` + style + `"></span>`
}

// atTheFoot is the first paragraph under a tall picture, with a word beside a cell of this style.
func atTheFoot(style string) string {
	return `<svg style="display:block;width:900px;height:3000px"></svg>` + strings.Replace(firstParagraph, "thing", besideCell(style), 1)
}

func plantedPage(t *testing.T, font string, first, second, after string) []string {
	t.Helper()
	root := t.TempDir()
	page := "<!DOCTYPE html><meta charset=utf-8>" + plantedStyle + "<main><p>" + first + "</p><p>" + second + "</p>" + after + "</main>"
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	script, err := pagetext.Expression(map[string]int{"m": 1})
	if err != nil {
		t.Fatal(err)
	}
	texts, _, err := browser.Inspect(root, font, browser.Step{Width: pagetext.Width, Expression: script})
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := pagetext.ReadDrawn(texts[0])
	if err != nil {
		t.Fatal(err)
	}
	var printed []pagetext.PrintedWord
	for index, text := range strings.Fields(firstParagraph + " " + secondParagraph) {
		printed = append(printed, pagetext.PrintedWord{Text: text, Page: 1, X: float64(index), Font: "CMR10", Points: 10})
	}
	var kinds []string
	for _, one := range pagetext.Compare(pagetext.Print{Words: printed}, drawn) {
		if !slices.Contains(kinds, one.Kind) {
			kinds = append(kinds, one.Kind)
		}
	}
	return kinds
}

func TestFaultsPlantedInAPageOfWords(t *testing.T) {
	if testing.Short() {
		t.Skip("starts local Chromium; runs in full gate")
	}
	if _, err := os.Stat(browser.DefaultBrowser()); err != nil {
		t.Skip("no Chromium")
	}
	t.Setenv(browser.EndpointVariable, "")
	font := strings.TrimSpace(command.Capture(command.TeXLiveProgram("kpsewhich"), "latinmodern-math.otf"))
	wrap := func(open, shut string) string {
		return strings.Replace(firstParagraph, "thing", open+"thing"+shut, 1)
	}
	for name, one := range map[string]struct{ first, second, after, want string }{
		"clean":       {firstParagraph, secondParagraph, `<p><math id="m"><mi>x</mi></math></p><nav id="contents">Contents</nav>`, ""},
		"lost":        {strings.Replace(firstParagraph, "thing ", "", 1), secondParagraph, "", "lost"},
		"twice":       {strings.Replace(firstParagraph, "thing ", "thing thing ", 1), secondParagraph, "", "added"},
		"swapped":     {secondParagraph, firstParagraph, "", "order"},
		"gone":        {wrap(`<span style="display:none">`, "</span>"), secondParagraph, "", "hidden"},
		"invisible":   {wrap(`<span style="visibility:hidden">`, "</span>"), secondParagraph, "", "hidden"},
		"transparent": {wrap(`<span style="color:transparent">`, "</span>"), secondParagraph, "", "hidden"},
		"cut":         {strings.Replace(firstParagraph, "thing about", `thing <span class="cut">about</span>`, 1), secondParagraph, "", "hidden"},
		// A word reaches over the empty cell beside its own, which paints nothing there; one with a ground covers it.
		"over a cell":  {strings.Replace(firstParagraph, "thing", besideCell(""), 1), secondParagraph, "", ""},
		"under a cell": {strings.Replace(firstParagraph, "thing", besideCell(";background:#fff"), 1), secondParagraph, "", "covered"},
		// At the foot of a long page the window cannot go on until the word is in its middle (papers4/1074): what stands there says nothing of it.
		"at the foot":         {atTheFoot(""), secondParagraph, "", ""},
		"covered at the foot": {atTheFoot(";background:#fff"), secondParagraph, "", "covered"},
		"covered":             {firstParagraph, secondParagraph, `<div class="cover">&nbsp;</div>`, "covered"},
	} {
		if got := strings.Join(plantedPage(t, font, one.first, one.second, one.after), " "); got != one.want {
			t.Errorf("%s: found %q, want %q", name, got, one.want)
		}
	}
}

// wordsOfPage reads what the words script reads of a page besides its words.
func wordsOfPage(t *testing.T, body string) pagetext.Page {
	t.Helper()
	if testing.Short() {
		t.Skip("starts local Chromium; runs in full gate")
	}
	if _, err := os.Stat(browser.DefaultBrowser()); err != nil {
		t.Skip("no Chromium")
	}
	t.Setenv(browser.EndpointVariable, "")
	const style = `<style>body{margin:0;width:800px}.scroll{overflow-x:auto;width:200px}td,.display_math{white-space:nowrap}` +
		`.display_math{overflow-x:auto;width:300px}img{display:inline-block;width:100px;height:80px}` +
		`.slant{display:inline-block;width:40px;height:40px;background-image:linear-gradient(to top right,#fff 49%,#000 50%)}</style>`
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("<!DOCTYPE html><meta charset=utf-8>"+style+"<main>"+body+"</main>"), 0o600); err != nil {
		t.Fatal(err)
	}
	script, err := pagetext.Expression(nil)
	if err != nil {
		t.Fatal(err)
	}
	font := strings.TrimSpace(command.Capture(command.TeXLiveProgram("kpsewhich"), "latinmodern-math.otf"))
	texts, _, err := browser.Inspect(root, font, browser.Step{Width: pagetext.Width, Expression: script})
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := pagetext.ReadDrawn(texts[0])
	if err != nil {
		t.Fatal(err)
	}
	return drawn
}

func TestWhatStandsBeyondTheWindowOrAScrollingBox(t *testing.T) {
	long := strings.Repeat("wordwordwordwordwordwordwordwordwordword ", 3)
	space := `<math><mi>x</mi><mspace width="900px"/></math>`
	if boxes := wordsOfPage(t, `<div class="display_math">`+space+`</div>`).Beyond; len(boxes) != 1 || !boxes[0].Empty {
		t.Errorf("only space beyond: %+v", boxes)
	}
	for name, one := range map[string]struct{ body, where string }{
		"clean": {`<p>Short text.</p><div class="scroll"><table><tr><td>1.0</td></tr></table></div>` +
			`<div class="display_math">x = y</div>`, ""},
		"text":    {`<p style="white-space:nowrap">` + strings.Repeat(long, 3) + `</p>`, "text"},
		"table":   {`<div class="scroll"><table><tr><td>` + long + `</td></tr></table></div>`, "table"},
		"display": {`<div class="display_math">` + long + `</div>`, "display"},
		"cut":     {`<table><tr><td><div class="scroll" style="width:30px">3.9551</div></td></tr></table>`, "table"},
	} {
		var wheres []string
		for _, box := range wordsOfPage(t, one.body).Beyond {
			if box.Empty {
				t.Errorf("%s: %+v", name, box)
			}
			if !slices.Contains(wheres, box.Where) {
				wheres = append(wheres, box.Where)
			}
		}
		if got := strings.Join(wheres, " "); got != one.where {
			t.Errorf("%s: %q, want %q", name, got, one.where)
		}
	}
}

func TestPicturesSlantedLinesAndLinksAreRead(t *testing.T) {
	boxes := wordsOfPage(t, `<p><img src="a.svg"> <img src="b.svg"></p><p><img src="c.svg"></p>`).Pictures
	if len(boxes) != 3 || boxes[1].Left <= boxes[0].Left || boxes[2].Top <= boxes[0].Top {
		t.Errorf("pictures %+v", boxes)
	}
	if got := wordsOfPage(t, `<p><span class="slant"></span></p>`).Diagonals; got != 1 {
		t.Errorf("%d slanted lines", got)
	}
	read := wordsOfPage(t, `<p><a href="#one">1</a> <a href="#gone">2</a> <a href="https://a.org/">site</a></p>`+
		`<p id="one">[1] Alpha, A. Graphs.</p><a class="skip-link" href="#one">Skip</a>`)
	links := map[string]pagetext.ShownLink{}
	for _, link := range read.Links {
		links[link.Text] = link
	}
	target := func(name string) string {
		if at := links[name].Target; at != nil {
			return *at
		}
		return "-"
	}
	if !strings.Contains(target("1"), "Alpha") || target("2") != "" || target("site") != "-" || !links["Skip"].Added {
		t.Errorf("links %+v", read.Links)
	}
}

// Where the page draws its blocks, and which stand beside each other (pagetext/standing.go).
func TestTheBlocksOfThePage(t *testing.T) {
	page := wordsOfPage(t, `<style>p{margin:0 0 10px}.row{display:flex;gap:40px}.low{margin-top:16px}</style>`+
		`<h2>Head</h2><p style="padding:0 50px;text-align:center">middle<br>of <math><mi>x</mi></math> two</p><p>left</p>`+
		`<div class="row"><div><p>Anna</p><p>one</p></div><div class="low"><p><small>1</small>Bertha</p></div><div><svg style="display:block" width="20" height="20"></svg><p>Clara</p></div></div>`+
		`<table><tr><td><p>cell</p></td><td><p style="margin-top:9px">other</p></td></tr></table>`)
	block := func(text string) (pagetext.Word, pagetext.Block) {
		at := slices.IndexFunc(page.Words, func(word pagetext.Word) bool { return word.Text == text })
		if at < 0 {
			t.Fatalf("no word %s among %+v", text, page.Words)
		}
		return page.Words[at], page.Blocks[page.Words[at].Block]
	}
	_, middle := block("middle")
	if len(middle.Lines) != 2 || middle.Left != 50 || middle.Right != 750 {
		t.Fatalf("the block in the middle: %+v", middle)
	}
	for _, line := range middle.Lines {
		if off := (line[0] - middle.Left) - (middle.Right - line[1]); off < -1 || off > 1 {
			t.Errorf("a line in the middle: %+v", middle)
		}
	}
	if _, left := block("left"); len(left.Lines) != 1 || left.Lines[0][0] != left.Left || left.Heading || left.Cell {
		t.Errorf("the block at the left: %+v", left)
	}
	if _, head := block("Head"); !head.Heading {
		t.Errorf("the heading: %+v", head)
	}
	if _, cell := block("cell"); !cell.Cell {
		t.Errorf("the cell: %+v", cell)
	}
	// The cells of a table and a block that begins with a picture are not beside others; a block is known by the largest word of its first line.
	anna, _ := block("Anna")
	if len(page.Beside) != 1 || page.Beside[0][0] != anna.Number {
		t.Fatalf("beside each other: %v", page.Beside)
	}
	if bertha := page.Words[page.Beside[0][1]]; bertha.Text != "Bertha" && bertha.Text != "1Bertha" || bertha.Top-anna.Top < 14 {
		t.Errorf("the second block: %+v beside %+v", bertha, anna)
	}
}
