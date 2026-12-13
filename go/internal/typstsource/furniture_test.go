package typstsource

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// furnSpecWord is one word of a synthetic layout page: text and box (top y, height 9
// unless h sets it, for a title line set large).
type furnSpecWord struct {
	text          string
	x0, x1        float64
	y             float64
	h             float64
	size, minSize float64
}

// furnWords lays texts from x0 at y, each 30pt wide with 6pt gaps.
func furnWords(y, x0 float64, texts ...string) []furnSpecWord {
	out := []furnSpecWord{}
	for index, text := range texts {
		x := x0 + float64(index)*36
		out = append(out, furnSpecWord{text: text, x0: x, x1: x + 30, y: y})
	}
	return out
}

// furnBodyLines is a dense body: lines of four words from y0, 12pt pitch.
func furnBodyLines(y0 float64, count int) [][]furnSpecWord {
	lines := [][]furnSpecWord{}
	for line := 0; line < count; line++ {
		lines = append(lines, furnWords(y0+float64(line)*12, 54,
			"alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta", "iota", "kappa", "lambda", "mu", "nu"))
	}
	return lines
}

// furnPageOf assembles a layout page from its lines (line numbers in order).
func furnPageOf(lines [][]furnSpecWord) layoutPage {
	page := layoutPage{Width: 612, Height: 792}
	for number, line := range lines {
		for _, word := range line {
			height := word.h
			if height == 0 {
				height = 9
			}
			box := []float64{word.x0, word.y, word.x1, word.y + height}
			page.Words = append(page.Words, layoutWord{Boxes: [][]float64{box}, Text: word.text, Line: number + 1,
				Size: word.size, MinSize: word.minSize})
			page.Boxes = append(page.Boxes, [4]float64{word.x0, word.y, word.x1, word.y + height})
		}
	}
	return page
}

func furnSetup() pageSetup {
	return pageSetup{width: 612, height: 792, left: 54, right: 54, top: 90, bottom: 90, columns: 1}
}

func TestCentredFootFolio(t *testing.T) {
	pages := []layoutPage{}
	for page := 1; page <= 4; page++ {
		lines := furnBodyLines(100, 40)
		lines = append(lines, []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})
		pages = append(pages, furnPageOf(lines))
	}
	pattern := furnitureFromPages(pages, furnSetup())
	if got, want := pattern.bandExpr("foot"), "align(center)[#context counter(page).display()]"; got != want {
		t.Errorf("foot expr = %q, want %q", got, want)
	}
	if got := pattern.bandExpr("head"); got != "" {
		t.Errorf("head expr = %q, want none", got)
	}
}

// An ACM-style head: even pages carry the conference string left and the short authors
// right, odd pages the short title left and the conference right; the first page is plain.
func TestHeadPerParity(t *testing.T) {
	conf := []string{"WWW", "Companion", "’26,", "April", "13–17,", "2026,", "Dubai,", "United", "Arab", "Emirates."}
	authors := []string{"Mengze", "Hong", "et", "al."}
	title := []string{"CiteLLM:", "An", "Agentic", "Platform", "for", "Trustworthy", "Scientific", "Reference", "Discovery"}
	head := func(left []string, leftX float64, right []string, rightX float64) []furnSpecWord {
		line := furnWords(65, leftX, left...)
		return append(line, furnWords(65, rightX, right...)...)
	}
	body := func() [][]furnSpecWord { return furnBodyLines(95, 40) }
	pages := []layoutPage{furnPageOf(body())}
	for page := 2; page <= 6; page++ {
		line := head(conf, 54, authors, 430)
		if page%2 == 1 {
			line = head(title, 54, conf, 230)
		}
		pages = append(pages, furnPageOf(append([][]furnSpecWord{line}, body()...)))
	}
	pattern := furnitureFromPages(pages, furnSetup())
	expr := pattern.bandExpr("head")
	for _, want := range []string{
		"context if here().page() == 1 { none }",
		"calc.odd(here().page())",
		"grid(columns: (1fr, auto, 1fr)",
		"Mengze", "CiteLLM", "Trustworthy",
	} {
		if !strings.Contains(expr, want) {
			t.Errorf("head expr lacks %q:\n%s", want, expr)
		}
	}
	if strings.Contains(expr, ".display()") {
		t.Errorf("head expr prints a counter where LaTeX prints no folio:\n%s", expr)
	}
	if got := pattern.bandExpr("foot"); got != "" {
		t.Errorf("foot expr = %q, want none", got)
	}
}

// A plain first page (centred foot folio) against headings pages (head folio at the
// outer edge with the section text): each band branches on the first page.
func TestPlainFirstPageAgainstHeadings(t *testing.T) {
	body := func() [][]furnSpecWord { return furnBodyLines(100, 40) }
	plainFirst := furnPageOf(append(body(), []furnSpecWord{{text: "1", x0: 300, x1: 312, y: 720}}))
	even := furnPageOf(append([][]furnSpecWord{
		append(furnWords(70, 54, "2"), furnWords(70, 430, "Some", "Section")...),
	}, body()...))
	odd := furnPageOf(append([][]furnSpecWord{
		append(furnWords(70, 54, "Some", "Section"), furnWords(70, 520, "3")...),
	}, body()...))
	even4 := furnPageOf(append([][]furnSpecWord{
		append(furnWords(70, 54, "4"), furnWords(70, 430, "Some", "Section")...),
	}, body()...))
	odd5 := furnPageOf(append([][]furnSpecWord{
		append(furnWords(70, 54, "Some", "Section"), furnWords(70, 520, "5")...),
	}, body()...))
	pattern := furnitureFromPages([]layoutPage{plainFirst, even, odd, even4, odd5}, furnSetup())
	foot := pattern.bandExpr("foot")
	if !strings.Contains(foot, "here().page() == 1") || !strings.Contains(foot, "align(center)[#context counter(page).display()]") {
		t.Errorf("foot expr = %s, want the plain first page centred", foot)
	}
	head := pattern.bandExpr("head")
	if !strings.Contains(head, "calc.odd") || !strings.Contains(head, "Some") || !strings.Contains(head, "counter(page).display()") {
		t.Errorf("head expr = %s, want outer folios with the section text", head)
	}
}

// Heads that change from page to page (chapter heads) print no guessed text; the stable
// folio still prints.
func TestVariableHeadsPrintNoText(t *testing.T) {
	heads := []string{"", "Alpha", "Bravo", "Charlie", "Delta", "Echo", "Foxtrot"}
	pages := []layoutPage{}
	for page := 1; page <= 6; page++ {
		lines := furnBodyLines(100, 40)
		if page > 1 {
			lines = append([][]furnSpecWord{furnWords(70, 54, "Chapter", heads[page], "Head")}, lines...)
		}
		lines = append(lines, []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})
		pages = append(pages, furnPageOf(lines))
	}
	pattern := furnitureFromPages(pages, furnSetup())
	if got := pattern.bandExpr("head"); got != "" {
		t.Errorf("head expr = %q, want none for changing heads", got)
	}
	if got := pattern.bandExpr("foot"); !strings.Contains(got, "counter(page).display()") {
		t.Errorf("foot expr = %q, want the stable folio", got)
	}
}

// A volume whose folios start at 215: the digit token is still the folio (its sequence
// offset), printed as the page number plus the offset. A short document's classes of one
// page each print the folio all its later pages agree on.
func TestFolioSequenceOffset(t *testing.T) {
	pages := []layoutPage{}
	for page := 0; page < 3; page++ {
		lines := append(furnBodyLines(100, 40), []furnSpecWord{{text: itoa(215 + page), x0: 300, x1: 320, y: 720}})
		pages = append(pages, furnPageOf(lines))
	}
	pattern := furnitureFromPages(pages, furnSetup())
	if got := pattern.bandExpr("foot"); !strings.Contains(got, "here().page() + (214)") || strings.Contains(got, "here().page() == 1") {
		t.Errorf("foot expr = %q, want the folio at offset 214 on every page", got)
	}
}

// A title page's large title line stands above the derived top margin on some classes
// (papers5/1229): it is inside the block and must not print as a running head.
func TestTitleLineIsNotAHead(t *testing.T) {
	title := []furnSpecWord{
		{text: "A", x0: 180, x1: 230, y: 55, h: 22}, {text: "Long", x0: 240, x1: 300, y: 55, h: 22},
		{text: "Title", x0: 310, x1: 370, y: 55, h: 22},
	}
	first := furnPageOf(append([][]furnSpecWord{title}, furnBodyLines(120, 40)...))
	pages := []layoutPage{first}
	for page := 2; page <= 3; page++ {
		lines := append(furnBodyLines(100, 40), []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})
		pages = append(pages, furnPageOf(lines))
	}
	pattern := furnitureFromPages(pages, furnSetup())
	if got := pattern.bandExpr("head"); got != "" {
		t.Errorf("head expr = %q, want none (the title line is no head)", got)
	}
	if got := pattern.bandExpr("foot"); !strings.Contains(got, "counter(page).display()") {
		t.Errorf("foot expr = %q, want the folio", got)
	}
}

// Two pages in the part (a book's front-matter part) read no pattern; a sparse third
// page does not stop the pattern either (a short paper's last page).
func TestTwoPagesReadNoPattern(t *testing.T) {
	page := func(number int) layoutPage {
		lines := append(furnBodyLines(100, 40), []furnSpecWord{{text: itoa(number), x0: 300, x1: 312, y: 720}})
		return furnPageOf(lines)
	}
	two := furnitureFromPages([]layoutPage{page(1), page(2)}, furnSetup())
	if two.bandExpr("foot") != "" {
		t.Errorf("two-page foot expr = %q, want none", two.bandExpr("foot"))
	}
	sparse := furnPageOf(furnBodyLines(100, 3))
	three := furnitureFromPages([]layoutPage{page(1), page(2), sparse}, furnSetup())
	if got := three.bandExpr("foot"); !strings.Contains(got, "counter(page).display()") {
		t.Errorf("three-page foot expr = %q, want the folio", got)
	}
}

func TestNoFurnitureNoArgument(t *testing.T) {
	pages := []layoutPage{furnPageOf(furnBodyLines(100, 40)), furnPageOf(furnBodyLines(100, 40))}
	if pattern := furnitureFromPages(pages, furnSetup()); pattern.bandExpr("head") != "" || pattern.bandExpr("foot") != "" {
		t.Errorf("pattern = %+v, want no band expression", pattern)
	}
	slide := pageSetup{width: 362.8, height: 272.1, left: 20, right: 20, top: 30, bottom: 30, columns: 1}
	if pattern := furnitureFromPages(pages, slide); pattern.bandExpr("head") != "" || pattern.bandExpr("foot") != "" {
		t.Errorf("slide pattern = %+v, want no band expression", pattern)
	}
	setup := furnSetup()
	for _, line := range setup.pageLines() {
		if strings.Contains(line, "header:") || strings.Contains(line, "footer:") {
			t.Errorf("page line = %q, want no furniture argument", line)
		}
	}
}

// The derivation end to end through an inline layout: the #set page line carries the
// footer, and the whole line compiles to folios on the printed pages.
func TestFurnitureThroughDeriveAndCompile(t *testing.T) {
	wordsOf := func(page layoutPage) []any {
		words := []any{}
		for _, word := range page.Words {
			boxes := []any{}
			for _, box := range word.Boxes {
				boxes = append(boxes, []any{box[0], box[1], box[2], box[3]})
			}
			words = append(words, map[string]any{"boxes": boxes, "text": word.Text, "line": float64(word.Line)})
		}
		return words
	}
	pages := []layoutPage{}
	for page := 1; page <= 5; page++ {
		lines := furnBodyLines(100, 40)
		head := furnWords(70, 54, "Running", "Head")
		lines = append([][]furnSpecWord{head}, lines...)
		lines = append(lines, []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})
		pages = append(pages, furnPageOf(lines))
	}
	inlinePages := []any{}
	for _, page := range pages {
		inlinePages = append(inlinePages, map[string]any{
			"width": 612.0, "height": 792.0, "words": wordsOf(page)})
	}
	setup := derivePageSetup(nil, layoutPages(map[string]any{"pages": inlinePages}))
	line := setup.pageLines()[0]
	if !strings.Contains(line, "footer:") || !strings.Contains(line, "header:") {
		t.Fatalf("page line = %q, want header and footer", line)
	}
	typst, errTypst := exec.LookPath("typst")
	pdftotext, errText := exec.LookPath("pdftotext")
	if errTypst != nil || errText != nil {
		t.Skip("typst or pdftotext is not installed")
	}
	dir := t.TempDir()
	source := line + "\n\nBody text.\n#pagebreak()\nBody text.\n#pagebreak()\nBody text.\n"
	main := filepath.Join(dir, "main.typ")
	if err := os.WriteFile(main, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", main).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s\n%s", err, output, source)
	}
	text, err := exec.Command(pdftotext, filepath.Join(dir, "main.pdf"), "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	printed := string(text)
	for _, want := range []string{"Running", "Head"} {
		if strings.Count(printed, want) < 3 {
			t.Errorf("printed text lacks %q on every page:\n%s", want, printed)
		}
	}
	for _, folio := range []string{"1", "2", "3"} {
		if !strings.Contains(printed, "\n"+folio+"\n") && !strings.Contains(printed, folio) {
			t.Errorf("printed text lacks folio %s:\n%s", folio, printed)
		}
	}
}

// A two-line head compiles (the multi-line block form) and prints both lines.
func TestMultiLineHeadCompiles(t *testing.T) {
	pattern := furnPattern{
		byClass: map[string]map[string][]furnLine{
			"first": {},
			"odd": {"head": {
				{segments: []furnSegment{{words: []string{"Running"}, folio: -1, class: "left"}}},
				{segments: []furnSegment{{words: []string{"Second", "Line"}, folio: -1, class: "left"}}},
			}},
			"even": {},
		},
	}
	expr := pattern.bandExpr("head")
	if !strings.Contains(expr, "block[") {
		t.Fatalf("head expr = %s, want the multi-line block", expr)
	}
	typst, errTypst := exec.LookPath("typst")
	if errTypst != nil {
		t.Skip("typst is not installed")
	}
	dir := t.TempDir()
	main := filepath.Join(dir, "main.typ")
	source := "#set page(width: 612pt, height: 792pt, margin: (left: 54pt, right: 54pt, top: 90pt, bottom: 90pt), header: " + expr + ")\n\nBody.\n"
	if err := os.WriteFile(main, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", main).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s\n%s", err, output, source)
	}
}

// A first page's line read as a head (a title apart from the block by its skip) is one
// page's reading with no majority: it does not print (papers4/1089 printed its title
// twice on page 1), while the body pages' folio still does.
func TestFirstPageTextNeedsABodyClass(t *testing.T) {
	body := func() [][]furnSpecWord { return furnBodyLines(100, 40) }
	pages := []layoutPage{furnPageOf(append([][]furnSpecWord{furnWords(70, 200, "How", "to", "validate")}, body()...))}
	for page := 2; page <= 4; page++ {
		pages = append(pages, furnPageOf(append([][]furnSpecWord{furnWords(70, 520, strconv.Itoa(page))}, body()...)))
	}
	head := furnitureFromPages(pages, furnSetup()).bandExpr("head")
	if strings.Contains(head, "validate") || !strings.Contains(head, "counter(page).display()") {
		t.Errorf("head expr = %s, want the folio without the first page's title", head)
	}
}

// A left and a right head text share one line.
func TestSharedHeadLine(t *testing.T) {
	line := furnLine{segments: []furnSegment{
		{words: []string{"A", "Long", "Title"}, folio: -1, class: "left"},
		{words: []string{"Authors"}, folio: -1, class: "right"},
	}}
	if got := furnLineExpr(line, 0); got != "[A Long Title #h(1fr) Authors]" {
		t.Errorf("left/right line = %s", got)
	}
	// A centred head with a right folio stays centred on the line (amsart); two right
	// segments share the right slot (llncs: title, then folio).
	centred := furnLine{segments: []furnSegment{
		{words: []string{"TITLE"}, folio: -1, class: "centre"},
		{words: []string{"3"}, folio: 0, class: "right"},
	}}
	if got := furnLineExpr(centred, 0); !strings.HasPrefix(got, "grid(columns: (1fr, auto, 1fr), align(left)[], align(center)[TITLE]") {
		t.Errorf("centred line = %s", got)
	}
	right := furnLine{segments: []furnSegment{
		{words: []string{"UniPose"}, folio: -1, class: "right"},
		{words: []string{"3"}, folio: 0, class: "right"},
	}}
	if got := furnLineExpr(right, 0); got != "align(right)[UniPose #h(2em) #context counter(page).display()]" {
		t.Errorf("right line = %s", got)
	}
}

// A head line set smaller than the body prints at its recorded size; one at the body
// size prints as it is.
func TestHeadPrintsAtItsRecordedSize(t *testing.T) {
	small := furnLine{segments: []furnSegment{{words: []string{"Head"}, folio: -1, class: "left"}}, size: 8}
	if got := furnLinesExpr([]furnLine{small}, 10, 0); got != "text(size: 8pt)[#align(left)[Head]]" {
		t.Errorf("small head = %s", got)
	}
	small.size = 10.2
	if got := furnLinesExpr([]furnLine{small}, 10, 0); got != "align(left)[Head]" {
		t.Errorf("body-size head = %s", got)
	}
	page := wirePage(layoutPageWire{
		Words:  []layoutWord{{Text: "H2", Glyphs: []layoutGlyphLink{{Glyph: "p1-g1"}, {Glyph: "p1-g2"}}}},
		Glyphs: []layoutGlyph{{ID: "p1-g1", Size: 7.97}, {ID: "p1-g2", Size: 4.98}},
	})
	if word := page.Words[0]; word.Size != 7.97 || word.MinSize != 4.98 {
		t.Errorf("word sizes = %v, %v, want the first glyph's and the smallest", word.Size, word.MinSize)
	}
}

// acmart's journal head carries its folio inside one long segment ("2 • Authors",
// "Title • 3"): the folio prints as the counter, the text as recorded.
func TestFolioInsideALongHeadSegment(t *testing.T) {
	body := func() [][]furnSpecWord { return furnBodyLines(100, 40) }
	tight := func(x0 float64, texts ...string) []furnSpecWord {
		out := []furnSpecWord{}
		for index, text := range texts {
			x := x0 + float64(index)*22
			out = append(out, furnSpecWord{text: text, x0: x, x1: x + 20, y: 70})
		}
		return out
	}
	pages := []layoutPage{furnPageOf(body())}
	for page := 2; page <= 5; page++ {
		head := tight(54, strconv.Itoa(page), "•", "Ann", "Example")
		if page%2 == 1 {
			head = tight(400, "Short", "Title", "•", strconv.Itoa(page))
		}
		pages = append(pages, furnPageOf(append([][]furnSpecWord{head}, body()...)))
	}
	head := furnitureFromPages(pages, furnSetup()).bandExpr("head")
	for _, want := range []string{"#context counter(page).display() • Ann Example", "Short Title • #context counter(page).display()"} {
		if !strings.Contains(head, want) {
			t.Errorf("head expr lacks %q:\n%s", want, head)
		}
	}
}

// An unnumbered front matter before folio 1 ("– 1 –" on the sixth page, papers4/0971):
// the folio is the page number less five, its dashes kept, printed only from page 6;
// the line compiles and prints no folio before it.
func TestFolioAfterUnnumberedFrontMatter(t *testing.T) {
	pages := []layoutPage{}
	for page := 1; page <= 10; page++ {
		lines := furnBodyLines(100, 40)
		if page > 5 {
			lines = append(lines, furnWords(720, 260, "–", strconv.Itoa(page-5), "–"))
		}
		pages = append(pages, furnPageOf(lines))
	}
	setup := furnSetup()
	pattern := furnitureFromPages(pages, setup)
	setup.footerExpr = pattern.bandExpr("foot")
	if !strings.Contains(setup.footerExpr, `here().page() + (-5); if n > 0 [– #{str(n)} –]`) {
		t.Fatalf("foot expr = %s, want the offset folio with its dashes", setup.footerExpr)
	}
	typst, errTypst := exec.LookPath("typst")
	pdftotext, errText := exec.LookPath("pdftotext")
	if errTypst != nil || errText != nil {
		t.Skip("typst or pdftotext is not installed")
	}
	dir := t.TempDir()
	source := strings.Join(setup.pageLines(), "\n") + "\n\n" + strings.Repeat("Body.\n#pagebreak()\n", 6) + "Body.\n"
	main := filepath.Join(dir, "main.typ")
	if err := os.WriteFile(main, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", main).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s\n%s", err, output, source)
	}
	text, err := exec.Command(pdftotext, filepath.Join(dir, "main.pdf"), "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	if printed := strings.ReplaceAll(string(text), " ", ""); strings.Count(printed, "–") != 4 || !strings.Contains(printed, "–1–") || !strings.Contains(printed, "–2–") {
		t.Errorf("printed folios = %q, want – 1 – and – 2 – on pages 6 and 7 only", printed)
	}
}

// A class read from one page prints no text (papers/0136 printed "Article number, page
// 3 of 4" on every odd page from its page 3 alone), and a year on page 1 is no folio
// sequence ("©ESO 2026" set Typst's counter to 2026).
func TestOnePageClassPrintsNoText(t *testing.T) {
	body := func() [][]furnSpecWord { return furnBodyLines(100, 40) }
	pages := []layoutPage{
		furnPageOf(append([][]furnSpecWord{furnWords(70, 400, "©ESO", "2026")}, body()...)),
		furnPageOf(append([][]furnSpecWord{furnWords(70, 200, "Proofs", "manuscript")}, body()...)),
		furnPageOf(append(append([][]furnSpecWord{furnWords(70, 200, "Short", "Title")}, body()...),
			furnWords(720, 400, "Article", "number,", "page", "3", "of", "4"))),
		furnPageOf(append([][]furnSpecWord{furnWords(70, 200, "Proofs", "manuscript")}, body()...)),
	}
	pattern := furnitureFromPages(pages, furnSetup())
	head, foot := pattern.bandExpr("head"), pattern.bandExpr("foot")
	for _, absent := range []string{"Short", "Article", "2026", "counter(page)", "here().page() +"} {
		if strings.Contains(head+foot, absent) {
			t.Errorf("furniture prints %q:\nhead %s\nfoot %s", absent, head, foot)
		}
	}
	if !strings.Contains(head, "Proofs manuscript") {
		t.Errorf("head expr = %s, want the even head two pages agree on", head)
	}
}

// "page N of M": the folio beside another number prints alone, never the recorded "of 4".
func TestFolioBesideANumberPrintsAlone(t *testing.T) {
	pages := []layoutPage{}
	for page := 1; page <= 6; page++ {
		lines := append(furnBodyLines(100, 40), furnWords(720, 400, strconv.Itoa(page), "of", "6"))
		pages = append(pages, furnPageOf(lines))
	}
	foot := furnitureFromPages(pages, furnSetup()).bandExpr("foot")
	if strings.Contains(foot, "of") || !strings.Contains(foot, "counter(page).display()") {
		t.Errorf("foot expr = %s, want the folio alone", foot)
	}
}

// A head holding a formula (a script glyph, papers6/0499's "H^2_b") prints its folio only:
// the writer would print the formula flat.
func TestScriptedHeadPrintsItsFolioOnly(t *testing.T) {
	pages := []layoutPage{furnPageOf(furnBodyLines(100, 40))}
	for page := 2; page <= 6; page++ {
		head := []furnSpecWord{
			{text: "ACTION", x0: 200, x1: 240, y: 70, size: 7, minSize: 7},
			{text: "H2", x0: 246, x1: 256, y: 70, size: 7, minSize: 5},
			{text: strconv.Itoa(page), x0: 520, x1: 530, y: 70, size: 7, minSize: 7},
		}
		pages = append(pages, furnPageOf(append([][]furnSpecWord{head}, furnBodyLines(100, 40)...)))
	}
	head := furnitureFromPages(pages, furnSetup()).bandExpr("head")
	if strings.Contains(head, "ACTION") || strings.Contains(head, "H2") || !strings.Contains(head, "counter(page).display()") {
		t.Errorf("head expr = %s, want the folio only", head)
	}
}

// A table of contents on page 1: its dot leaders are many tiny words, which must not make
// the page's folio read as a large title line (papers6/1048's page-1 folio was missed).
func TestFirstPageFolioUnderDotLeaders(t *testing.T) {
	leaders := func() [][]furnSpecWord {
		lines := furnBodyLines(100, 40)
		for index := range lines {
			for dot := 0; dot < 30; dot++ {
				lines[index] = append(lines[index], furnSpecWord{text: ".", x0: 300 + float64(dot)*8, x1: 302 + float64(dot)*8, y: 100 + float64(index)*12 + 7, h: 1})
			}
		}
		return lines
	}
	pages := []layoutPage{}
	for page := 1; page <= 5; page++ {
		lines := furnBodyLines(100, 40)
		if page == 1 {
			lines = leaders()
		}
		pages = append(pages, furnPageOf(append(lines, []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})))
	}
	foot := furnitureFromPages(pages, furnSetup()).bandExpr("foot")
	if strings.Contains(foot, "here().page() == 1") || !strings.Contains(foot, "counter(page).display()") {
		t.Errorf("foot expr = %s, want the folio on every page, the first included", foot)
	}
}
