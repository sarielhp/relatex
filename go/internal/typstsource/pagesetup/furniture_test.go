package pagesetup

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
func furnPageOf(lines [][]furnSpecWord) LayoutPage {
	page := LayoutPage{Width: 612, Height: 792}
	for number, line := range lines {
		for _, word := range line {
			height := word.h
			if height == 0 {
				height = 9
			}
			box := []float64{word.x0, word.y, word.x1, word.y + height}
			page.Words = append(page.Words, LayoutWord{Boxes: [][]float64{box}, Text: word.text, Line: number + 1,
				Size: word.size, MinSize: word.minSize})
			page.Boxes = append(page.Boxes, [4]float64{word.x0, word.y, word.x1, word.y + height})
		}
	}
	return page
}

func furnSetup() PageSetup {
	return PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 90, Bottom: 90, Columns: 1}
}

func TestCentredFootFolio(t *testing.T) {
	pages := []LayoutPage{}
	for page := 1; page <= 4; page++ {
		lines := furnBodyLines(100, 40)
		lines = append(lines, []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})
		pages = append(pages, furnPageOf(lines))
	}
	pattern := furnitureFromPages(pages, furnSetup(), nil, 0)
	if got, want := pattern.bandExpr("foot"), "align(center)[#context counter(page).display()]"; got != want {
		t.Errorf("foot expr = %q, want %q", got, want)
	}
	if got := pattern.bandExpr("head"); got != "" {
		t.Errorf("head expr = %q, want none", got)
	}
}

// An ACM-style head: even pages carry the conference string left and the short authors
// right, odd pages the short title left and the conference right; the first page is plain.
// The conference string stands at the left edge: it prints flush left, the authors flush
// right (not a centred middle column).
func TestHeadPerParity(t *testing.T) {
	conf := []string{"WWW", "Companion", "’26,", "April", "13–17,", "2026,", "Dubai,", "United", "Arab", "Emirates."}
	authors := []string{"Mengze", "Hong", "et", "al."}
	title := []string{"CiteLLM:", "An", "Agentic", "Platform", "for", "Trustworthy", "Scientific", "Reference", "Discovery"}
	head := func(left []string, leftX float64, right []string, rightX float64) []furnSpecWord {
		line := furnWords(65, leftX, left...)
		return append(line, furnWords(65, rightX, right...)...)
	}
	body := func() [][]furnSpecWord { return furnBodyLines(95, 40) }
	pages := []LayoutPage{furnPageOf(body())}
	for page := 2; page <= 6; page++ {
		line := head(conf, 54, authors, 430)
		if page%2 == 1 {
			line = head(title, 54, conf, 230)
		}
		pages = append(pages, furnPageOf(append([][]furnSpecWord{line}, body()...)))
	}
	pattern := furnitureFromPages(pages, furnSetup(), nil, 0)
	expr := pattern.bandExpr("head")
	for _, want := range []string{
		"context if here().page() == 1 { none }",
		"calc.odd(here().page())",
		"#h(1fr) Mengze",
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
	pattern := furnitureFromPages([]LayoutPage{plainFirst, even, odd, even4, odd5}, furnSetup(), nil, 0)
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
	pages := []LayoutPage{}
	for page := 1; page <= 6; page++ {
		lines := furnBodyLines(100, 40)
		if page > 1 {
			lines = append([][]furnSpecWord{furnWords(70, 54, "Chapter", heads[page], "Head")}, lines...)
		}
		lines = append(lines, []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})
		pages = append(pages, furnPageOf(lines))
	}
	pattern := furnitureFromPages(pages, furnSetup(), nil, 0)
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
	pages := []LayoutPage{}
	for page := 0; page < 3; page++ {
		lines := append(furnBodyLines(100, 40), []furnSpecWord{{text: itoa(215 + page), x0: 300, x1: 320, y: 720}})
		pages = append(pages, furnPageOf(lines))
	}
	pattern := furnitureFromPages(pages, furnSetup(), nil, 0)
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
	pages := []LayoutPage{first}
	for page := 2; page <= 3; page++ {
		lines := append(furnBodyLines(100, 40), []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})
		pages = append(pages, furnPageOf(lines))
	}
	pattern := furnitureFromPages(pages, furnSetup(), nil, 0)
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
	page := func(number int) LayoutPage {
		lines := append(furnBodyLines(100, 40), []furnSpecWord{{text: itoa(number), x0: 300, x1: 312, y: 720}})
		return furnPageOf(lines)
	}
	two := furnitureFromPages([]LayoutPage{page(1), page(2)}, furnSetup(), nil, 0)
	if two.bandExpr("foot") != "" {
		t.Errorf("two-page foot expr = %q, want none", two.bandExpr("foot"))
	}
	sparse := furnPageOf(furnBodyLines(100, 3))
	three := furnitureFromPages([]LayoutPage{page(1), page(2), sparse}, furnSetup(), nil, 0)
	if got := three.bandExpr("foot"); !strings.Contains(got, "counter(page).display()") {
		t.Errorf("three-page foot expr = %q, want the folio", got)
	}
}

func TestNoFurnitureNoArgument(t *testing.T) {
	pages := []LayoutPage{furnPageOf(furnBodyLines(100, 40)), furnPageOf(furnBodyLines(100, 40))}
	if pattern := furnitureFromPages(pages, furnSetup(), nil, 0); pattern.bandExpr("head") != "" || pattern.bandExpr("foot") != "" {
		t.Errorf("pattern = %+v, want no band expression", pattern)
	}
	slide := PageSetup{Width: 362.8, Height: 272.1, Left: 20, Right: 20, Top: 30, Bottom: 30, Columns: 1}
	if pattern := furnitureFromPages(pages, slide, nil, 0); pattern.bandExpr("head") != "" || pattern.bandExpr("foot") != "" {
		t.Errorf("slide pattern = %+v, want no band expression", pattern)
	}
	setup := furnSetup()
	for _, line := range setup.PageLines() {
		if strings.Contains(line, "header:") || strings.Contains(line, "footer:") {
			t.Errorf("page line = %q, want no furniture argument", line)
		}
	}
}

// The derivation end to end through an inline layout: the #set page line carries the
// footer, and the whole line compiles to folios on the printed pages.
func TestFurnitureThroughDeriveAndCompile(t *testing.T) {
	wordsOf := func(page LayoutPage) []any {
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
	pages := []LayoutPage{}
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
	setup := DerivePageSetup(nil, LayoutPages(map[string]any{"pages": inlinePages}))
	line := setup.PageLines()[0]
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
	if !strings.Contains(expr, "block(width: 100%)[") {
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
	pages := []LayoutPage{furnPageOf(append([][]furnSpecWord{furnWords(70, 200, "How", "to", "validate")}, body()...))}
	for page := 2; page <= 4; page++ {
		pages = append(pages, furnPageOf(append([][]furnSpecWord{furnWords(70, 520, strconv.Itoa(page))}, body()...)))
	}
	head := furnitureFromPages(pages, furnSetup(), nil, 0).bandExpr("head")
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
	page := WirePage(LayoutPageWire{
		Words:  []LayoutWord{{Text: "H2", Glyphs: []layoutGlyphLink{{Glyph: "p1-g1"}, {Glyph: "p1-g2"}}}},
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
	pages := []LayoutPage{furnPageOf(body())}
	for page := 2; page <= 5; page++ {
		head := tight(54, strconv.Itoa(page), "•", "Ann", "Example")
		if page%2 == 1 {
			head = tight(400, "Short", "Title", "•", strconv.Itoa(page))
		}
		pages = append(pages, furnPageOf(append([][]furnSpecWord{head}, body()...)))
	}
	head := furnitureFromPages(pages, furnSetup(), nil, 0).bandExpr("head")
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
	pages := []LayoutPage{}
	for page := 1; page <= 10; page++ {
		lines := furnBodyLines(100, 40)
		if page > 5 {
			lines = append(lines, furnWords(720, 260, "–", strconv.Itoa(page-5), "–"))
		}
		pages = append(pages, furnPageOf(lines))
	}
	setup := furnSetup()
	pattern := furnitureFromPages(pages, setup, nil, 0)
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
	source := strings.Join(setup.PageLines(), "\n") + "\n\n" + strings.Repeat("Body.\n#pagebreak()\n", 6) + "Body.\n"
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
	pages := []LayoutPage{
		furnPageOf(append([][]furnSpecWord{furnWords(70, 400, "©ESO", "2026")}, body()...)),
		furnPageOf(append([][]furnSpecWord{furnWords(70, 200, "Proofs", "manuscript")}, body()...)),
		furnPageOf(append(append([][]furnSpecWord{furnWords(70, 200, "Short", "Title")}, body()...),
			furnWords(720, 400, "Article", "number,", "page", "3", "of", "4"))),
		furnPageOf(append([][]furnSpecWord{furnWords(70, 200, "Proofs", "manuscript")}, body()...)),
	}
	pattern := furnitureFromPages(pages, furnSetup(), nil, 0)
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

// "page N of M": the folio prints with Typst's page count, never the recorded "of 6"; without the "of" the
// second number is the same on every page and prints as recorded.
func TestFolioBesideANumber(t *testing.T) {
	pages := []LayoutPage{}
	for page := 1; page <= 6; page++ {
		lines := append(furnBodyLines(100, 40), furnWords(50, 400, "Vol.", "6,", "page", strconv.Itoa(page), "(draft)"),
			furnWords(720, 400, strconv.Itoa(page), "of", "6"))
		pages = append(pages, furnPageOf(lines))
	}
	pattern := furnitureFromPages(pages, furnSetup(), nil, 0)
	if foot := pattern.bandExpr("foot"); !strings.Contains(foot, "[#context counter(page).display() of #context counter(page).final().first()]") {
		t.Errorf("foot expr = %s, want the folio and Typst's page count", foot)
	}
	if head := pattern.bandExpr("head"); !strings.Contains(head, "[Vol. 6, page #context counter(page).display() (draft)]") {
		t.Errorf("head expr = %s, want the line whole", head)
	}
}

// A head holding a formula (a script glyph, papers6/0499's "H^2_b") prints its folio only:
// the writer would print the formula flat.
func TestScriptedHeadPrintsItsFolioOnly(t *testing.T) {
	pages := []LayoutPage{furnPageOf(furnBodyLines(100, 40))}
	for page := 2; page <= 6; page++ {
		head := []furnSpecWord{
			{text: "ACTION", x0: 200, x1: 240, y: 70, size: 7, minSize: 7},
			{text: "H2", x0: 246, x1: 256, y: 70, size: 7, minSize: 5},
			{text: strconv.Itoa(page), x0: 520, x1: 530, y: 70, size: 7, minSize: 7},
		}
		pages = append(pages, furnPageOf(append([][]furnSpecWord{head}, furnBodyLines(100, 40)...)))
	}
	head := furnitureFromPages(pages, furnSetup(), nil, 0).bandExpr("head")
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
	pages := []LayoutPage{}
	for page := 1; page <= 5; page++ {
		lines := furnBodyLines(100, 40)
		if page == 1 {
			lines = leaders()
		}
		pages = append(pages, furnPageOf(append(lines, []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})))
	}
	foot := furnitureFromPages(pages, furnSetup(), nil, 0).bandExpr("foot")
	if strings.Contains(foot, "here().page() == 1") || !strings.Contains(foot, "counter(page).display()") {
		t.Errorf("foot expr = %s, want the folio on every page, the first included", foot)
	}
}

// A fused script mark (a glyph smaller than the word's largest and raised above its
// baseline) cuts a word into its full-size runs, leading or trailing. A word all at one
// size has no parts (it reads as its whole text: "Lia," is never "Li"), nor do small
// capitals set smaller on the baseline ("Smith" as S + small caps is never "S"), nor a
// word with a size not recorded.
func TestPrintedPartsCutAtScriptGlyphs(t *testing.T) {
	// kinds, one a character: F full size, S a raised script glyph, C a small capital on
	// the baseline, 0 no recorded size.
	word := func(text, kinds string) LayoutWord {
		glyphs, links := []layoutGlyph{}, []layoutGlyphLink{}
		for index, char := range []rune(text) {
			id := fmt.Sprintf("g%d", index)
			size, y := map[byte]float64{'F': 10, 'S': 7, 'C': 7, '0': 0}[kinds[index]], 100.0
			if kinds[index] == 'S' {
				y = 96.4
			}
			glyphs = append(glyphs, layoutGlyph{ID: id, Size: size, Text: string(char), Baseline: []float64{float64(index), y}})
			links = append(links, layoutGlyphLink{Glyph: id})
		}
		return WirePage(LayoutPageWire{Words: []LayoutWord{{Text: text, Glyphs: links}}, Glyphs: glyphs}).Words[0]
	}
	cases := []struct {
		word LayoutWord
		want []string
	}{
		{word("Lia,", "FFSF"), []string{"Li", ","}},
		{word("aDip", "SFFF"), []string{"Dip"}},
		{word("Lia,", "FFFF"), nil},
		{word("SMITH", "FCCCC"), nil},
		{word("Lia", "F0S"), nil},
	}
	for _, test := range cases {
		if got := test.word.PrintedParts(); !slices.Equal(got, test.want) {
			t.Errorf("%q parts = %q, want %q", test.word.Text, got, test.want)
		}
	}
	// Runs keeps the script runs too, in order: "Changa,∗," is Chang, then a,∗ raised, then ",".
	want := []GlyphRun{{Text: "Chang"}, {Text: "a,∗", Script: true}, {Text: ","}}
	if got := word("Changa,∗,", "FFFFFSSSF").Runs(); !slices.Equal(got, want) {
		t.Errorf("runs = %+v, want %+v", got, want)
	}
}

// A stored page from before the glyph text field records no glyph text: the word has no
// parts, so it reads only as its whole text.
func TestPrintedPartsNeedRecordedGlyphText(t *testing.T) {
	page := map[string]any{
		"glyphs": []any{
			map[string]any{"id": "g1", "size": 10.0, "baseline": []any{0.0, 100.0}},
			map[string]any{"id": "g2", "size": 10.0, "baseline": []any{5.0, 100.0}},
			map[string]any{"id": "g3", "size": 7.0, "baseline": []any{10.0, 96.4}},
		},
		"words": []any{map[string]any{"text": "Lia", "boxes": []any{[]any{0.0, 90.0, 15.0, 100.0}},
			"characters_to_glyphs": []any{map[string]any{"glyph": "g1"}, map[string]any{"glyph": "g2"}, map[string]any{"glyph": "g3"}}}},
	}
	word := layoutPagesFromAny([]any{page})[0].Words[0]
	if parts := word.PrintedParts(); parts != nil {
		t.Errorf("parts without glyph text = %q, want none", parts)
	}
	page["glyphs"].([]any)[0].(map[string]any)["text"] = "L"
	page["glyphs"].([]any)[1].(map[string]any)["text"] = "i"
	page["glyphs"].([]any)[2].(map[string]any)["text"] = "a"
	if parts := layoutPagesFromAny([]any{page})[0].Words[0].PrintedParts(); !slices.Equal(parts, []string{"Li"}) {
		t.Errorf("parts with glyph text = %q, want [Li]", parts)
	}
}

// furnWordRun lays texts from x0 at y, each width wide with gap points between them.
func furnWordRun(y, x0, width, gap float64, texts ...string) []furnSpecWord {
	out := []furnSpecWord{}
	for index, text := range texts {
		x := x0 + float64(index)*(width+gap)
		out = append(out, furnSpecWord{text: text, x0: x, x1: x + width, y: y})
	}
	return out
}

// furnHeadPages is five pages of a 40-line body, pages 2-5 headed by head(page) at y 70.
func furnHeadPages(head func(page int) []furnSpecWord) []LayoutPage {
	body := func() [][]furnSpecWord { return furnBodyLines(100, 40) }
	pages := []LayoutPage{furnPageOf(body())}
	for page := 2; page <= 5; page++ {
		pages = append(pages, furnPageOf(append([][]furnSpecWord{head(page)}, body()...)))
	}
	return pages
}

// amsart's head (\hfil text \hfil \llap{folio}): a long title centred in the block [54, 558]
// ends 8pt before the folio flush at the right edge, the folio flush left stands 4pt before
// the centred authors. The folio prints at the edge, the text centred (papers/0051,
// papers2/0431, papers/0185), not the whole line centred.
func TestEdgeFolioSplitsFromACentredText(t *testing.T) {
	head := furnitureFromPages(furnHeadPages(func(page int) []furnSpecWord {
		folio := strconv.Itoa(page)
		if page%2 == 1 {
			// eight words of 50pt, 4pt apart: 428pt centred on 306 (92 to 520), folio 548-558
			return append(furnWordRun(70, 92, 50, 4, "AA", "BB", "CC", "DD", "EE", "FF", "GG", "HH"),
				furnSpecWord{text: folio, x0: 548, x1: 558, y: 70})
		}
		return append([]furnSpecWord{{text: folio, x0: 54, x1: 64, y: 70}}, furnWordRun(70, 68, 56, 4, "II", "JJ", "KK", "LL", "MM", "NN", "OO", "PP")...)
	}), furnSetup(), nil, 0).bandExpr("head")
	for _, want := range []string{
		"align(center)[AA BB CC DD EE FF GG HH], align(right)[#context counter(page).display()]",
		"#place(left, dx: 0pt)[#context counter(page).display()]#place(center, dx: 0pt)[II JJ KK LL MM NN OO PP]",
	} {
		if !strings.Contains(head, want) {
			t.Errorf("head expr lacks %q:\n%s", want, head)
		}
	}
}

// A right-set "Page 3" keeps its folio in its segment: the rest stands right too.
func TestRightSetPageFolioStaysOneSegment(t *testing.T) {
	head := furnitureFromPages(furnHeadPages(func(page int) []furnSpecWord {
		return []furnSpecWord{{text: "Page", x0: 518, x1: 544, y: 70}, {text: strconv.Itoa(page), x0: 548, x1: 558, y: 70}}
	}), furnSetup(), nil, 0).bandExpr("head")
	want := "align(right)[Page #context counter(page).display()]"
	if strings.Count(head, want) != 2 || strings.Contains(head, "#h(") {
		t.Errorf("head expr = %q, want %q on both parities", head, want)
	}
}

// A long title set flush left (right) with its folio at the other edge is no centred title
// (papers/0098: fancyhdr's L and R fields; the centre of a 463pt title falls in the middle
// third).
func TestLongFlushTitleKeepsItsEdge(t *testing.T) {
	head := furnitureFromPages(furnHeadPages(func(page int) []furnSpecWord {
		folio := strconv.Itoa(page)
		if page%2 == 1 {
			return append(furnWordRun(70, 54, 50, 4, "AA", "BB", "CC", "DD", "EE", "FF", "GG", "HH"),
				furnSpecWord{text: folio, x0: 548, x1: 558, y: 70})
		}
		return append([]furnSpecWord{{text: folio, x0: 54, x1: 64, y: 70}}, furnWordRun(70, 130, 50, 4, "AA", "BB", "CC", "DD", "EE", "FF", "GG", "HH")...)
	}), furnSetup(), nil, 0).bandExpr("head")
	for _, want := range []string{
		"[AA BB CC DD EE FF GG HH #h(1fr) #context counter(page).display()]",
		"[#context counter(page).display() #h(1fr) AA BB CC DD EE FF GG HH]",
	} {
		if !strings.Contains(head, want) {
			t.Errorf("head expr lacks %q:\n%s", want, head)
		}
	}
}

// A right-set title with a quad before the folio on a narrow block (54 to 258) is not
// centred on the block: one right segment, the folio kept beside its title.
func TestRightSetTitleKeepsItsFolio(t *testing.T) {
	setup := furnSetup()
	setup.Right = 354
	head := furnitureFromPages(furnHeadPages(func(page int) []furnSpecWord {
		return append(furnWordRun(70, 156, 40, 4, "Short", "Title"), furnSpecWord{text: strconv.Itoa(page), x0: 248, x1: 258, y: 70})
	}), setup, nil, 0).bandExpr("head")
	if want := "align(right)[Short Title #context counter(page).display()]"; strings.Count(head, want) != 2 {
		t.Errorf("head expr = %q, want %q on both parities", head, want)
	}
}

// A line from the left edge ending in a year 6pt before the right edge is no centred text
// before a folio: the year stays in its segment.
func TestFullWidthLineEndingInAYearIsNotSplit(t *testing.T) {
	head := furnitureFromPages(furnHeadPages(func(_ int) []furnSpecWord {
		return append(furnWordRun(70, 54, 56, 4, "Journal", "of", "Things", "Volume", "Eight", "Issue", "Two", "Year"),
			furnSpecWord{text: "2015", x0: 534, x1: 558, y: 70})
	}), furnSetup(), nil, 0).bandExpr("head")
	if !strings.Contains(head, "Year 2015") || strings.Contains(head, "#h(1fr)") {
		t.Errorf("head expr splits the year off:\n%s", head)
	}
}

// A sparse or math-heavy odd page whose per-page median line gap exceeds the
// footskip keeps its centred folio when setup.Pitch records the body pitch
// (papers4/0969 page 5: 24.3pt page pitch vs 14.4pt body pitch, 30pt folio gap).
func TestSparsePageFolioUsesBodyPitch(t *testing.T) {
	pages := make([]LayoutPage, 6)
	for index := range pages {
		number := index + 1
		step := 14.4
		if number == 5 {
			step = 24.3 // sparse/display-heavy page inflates per-page median pitch
		}
		words := []LayoutWord{}
		line := 0
		for y := 710.0; y >= 150.0; y -= step {
			line++
			words = append(words, LayoutWord{
				Text: "word", Line: line, Boxes: [][]float64{{100, y, 480, y + 8}},
			})
		}
		words = append(words, LayoutWord{
			Text: strconv.Itoa(number), Line: line + 1, Boxes: [][]float64{{295, 740, 300, 748}},
		})
		pages[index] = LayoutPage{Width: 595.28, Height: 841.89, Number: number, Words: words}
	}
	setup := PageSetup{Width: 595.28, Height: 841.89, Left: 100, Right: 100, Top: 140, Bottom: 120, Pitch: 14.4, TextSize: 11}
	foot := furnitureFromPages(pages, setup, nil, 0).bandExpr("foot")
	want := "align(center)[#context counter(page).display()]"
	if foot != want {
		t.Errorf("foot expr = %q, want uniform %q across all pages", foot, want)
	}
	// Without body pitch, page 5's inflated gap drops the odd-page footer.
	setup.Pitch = 0
	if without := furnitureFromPages(pages, setup, nil, 0).bandExpr("foot"); !strings.Contains(without, "none") {
		t.Errorf("control foot expr without body pitch = %q, expected odd-page none", without)
	}
}
