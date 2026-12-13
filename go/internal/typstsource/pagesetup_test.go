package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// wordBoxes lays word boxes on lines between x0 and x1, ys apart, each word 38pt wide
// with 7pt gaps, the word starts jittered per line as justified text has them: the shape
// a text block's words have in a layout page.
func wordBoxes(x0, x1, y0, yStep float64, lines int) [][4]float64 {
	boxes := [][4]float64{}
	for line := 0; line < lines; line++ {
		y := y0 + float64(line)*yStep
		for x, index := x0, 0; ; index++ {
			start := x + float64((line*37+index*19)%35)
			if start+20 > x1 {
				break
			}
			end := min(start+38, x1)
			boxes = append(boxes, [4]float64{start, y, end, y + 8})
			x = start + 45
		}
		// The justified last word reaches the block's right edge.
		boxes = append(boxes, [4]float64{x1 - 38, y, x1, y + 8})
	}
	return boxes
}

// twoColumnPage is papers3/0624's IEEE letter page as its layout record measures it:
// 612x792, text block 49..563.5, two columns with a 12.24pt gutter between them.
func twoColumnPage() layoutPage {
	boxes := [][4]float64{}
	boxes = append(boxes, wordBoxes(49.1, 300, 80, 12, 55)...)
	boxes = append(boxes, wordBoxes(312.3, 563.5, 80, 12, 55)...)
	return layoutPage{Width: 612, Height: 792, Boxes: boxes}
}

// oneColumnPage is papers/0089's letter page: 612x792, text block 90..522, one column.
func oneColumnPage() layoutPage {
	return layoutPage{Width: 612, Height: 792, Boxes: wordBoxes(90.2, 522.6, 100, 13, 45)}
}

func TestPageSetupFromTwoColumnPages(t *testing.T) {
	// A title page first (full width), then body pages: the derivation skips page 1.
	title := layoutPage{Width: 612, Height: 792, Boxes: wordBoxes(49.1, 563.5, 120, 20, 3)}
	setup, ok := pageSetupFromPages([]layoutPage{title, twoColumnPage(), twoColumnPage()})
	if !ok {
		t.Fatal("no setup derived")
	}
	if setup.width != 612 || setup.height != 792 {
		t.Errorf("page = %v x %v, want the letter page", setup.width, setup.height)
	}
	if setup.columns != 2 {
		t.Errorf("columns = %d, want 2 (left %.1f right %.1f gutter %.1f)", setup.columns, setup.left, setup.right, setup.gutter)
	}
	if setup.gutter < 10 || setup.gutter > 20 {
		t.Errorf("gutter = %.1f, want about the recorded 12.24pt columnsep", setup.gutter)
	}
	if got := setup.textWidthPt(); got < 510 || got > 519 {
		t.Errorf("text width = %.1f, want about 514.4pt", got)
	}
	if lines := setup.pageLines(); !strings.Contains(lines[0], "columns: 2") || !strings.Contains(lines[1], "#set columns(gutter:") {
		t.Errorf("page lines = %v", lines)
	}
}

func TestPageSetupFromOneColumnPages(t *testing.T) {
	setup, ok := pageSetupFromPages([]layoutPage{oneColumnPage(), oneColumnPage()})
	if !ok {
		t.Fatal("no setup derived")
	}
	// Only two pages: both are read (there is no body page to skip to).
	if setup.columns != 1 {
		t.Errorf("columns = %d, want 1", setup.columns)
	}
	if setup.left < 85 || setup.left > 95 {
		t.Errorf("left margin = %.1f, want about 90.2pt", setup.left)
	}
}

// A sparse last page (a short paper's ending) must not pull the extent in: only full
// pages are read.
func TestPageSetupIgnoresSparsePages(t *testing.T) {
	sparse := layoutPage{Width: 612, Height: 792, Boxes: wordBoxes(300, 380, 300, 12, 3)}
	setup, ok := pageSetupFromPages([]layoutPage{twoColumnPage(), twoColumnPage(), sparse})
	if !ok || setup.columns != 2 {
		t.Fatalf("setup = %+v ok=%v, want the two-column derivation", setup, ok)
	}
	if setup.left < 40 || setup.left > 60 {
		t.Errorf("left margin = %.1f, want about 49.1pt (the sparse page's 300pt must not count)", setup.left)
	}
}

func TestPageSetupDefaultsWithoutLayout(t *testing.T) {
	setup := derivePageSetup(nil, layoutData{})
	if setup.width != defaultPageWidthPt || setup.left != defaultMarginPt || setup.columns != 1 {
		t.Errorf("default setup = %+v", setup)
	}
	if setup.textSize != defaultTextSizePt {
		t.Errorf("default text size = %v, want Typst's 11pt", setup.textSize)
	}
}

// documentTextSize: the normalsize is the size most characters are set in, as recorded
// in style size_sp (papers/0089's 11pt class sets its body at 10.95 TeX pt).
func TestDocumentTextSize(t *testing.T) {
	text := strings.Repeat("word ", 40)
	big := int64(717619)   // 10.95 TeX pt in scaled points
	small := int64(655360) // 10 TeX pt
	title := int64(1132462)
	mkSpan := func(size int64, value string) *paperdoc.Span {
		return &paperdoc.Span{Type: "text", Text: &value, Style: &paperdoc.Style{SizeSP: &size}}
	}
	node := func(spans ...*paperdoc.Span) *paperdoc.Node { return &paperdoc.Node{Content: spans} }
	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"body":  node(mkSpan(big, text), mkSpan(big, text), mkSpan(small, "a footnote word")),
		"title": node(mkSpan(title, "A Title")),
	}}
	if got := documentTextSize(doc); got != 10.91 {
		t.Errorf("text size = %v, want 10.91pt (10.95 TeX pt in bp)", got)
	}
	setup := derivePageSetup(doc, layoutData{})
	if line := setup.textLine(false, "", ""); line != "#set text(size: 10.91pt)" {
		t.Errorf("text line = %q", line)
	}
}

func TestLayoutPagesInline(t *testing.T) {
	page := twoColumnPage()
	words := []any{}
	for _, box := range page.Boxes {
		words = append(words, map[string]any{"boxes": []any{[]any{box[0], box[1], box[2], box[3]}}})
	}
	layout := map[string]any{"pages": []any{map[string]any{
		"width": 612.0, "height": 792.0, "words": words}}}
	data := layoutPages(layout)
	if len(data.first) != 1 || len(data.first[0].Boxes) != len(page.Boxes) {
		t.Fatalf("inline pages = %d pages, %d boxes", len(data.first), len(data.first[0].Boxes))
	}
	setup := derivePageSetup(nil, data)
	if setup.columns != 2 {
		t.Errorf("columns from inline layout = %d, want 2", setup.columns)
	}
}

func TestWideFloatOptions(t *testing.T) {
	widthSP := int64(516 * 65536)
	image := &paperdoc.Span{Type: "image", WidthSP: &widthSP}
	node := &paperdoc.Node{ID: "f1", Type: "figure_float", Children: []string{"p1"}}
	para := &paperdoc.Node{ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{image}}
	e := &exporter{nodes: map[string]*paperdoc.Node{"f1": node, "p1": para},
		page: pageSetup{width: 612, height: 792, left: 49, right: 49, columns: 2, gutter: 12}}
	if got := e.wideFloatOptions(node); !strings.Contains(got, `scope: "parent"`) {
		t.Errorf("wide float options = %q, want a parent-scope placement", got)
	}
	narrowSP := int64(200 * 65536)
	image.WidthSP = &narrowSP
	if got := e.wideFloatOptions(node); got != "" {
		t.Errorf("column float options = %q, want none", got)
	}
	e.page.columns = 1
	image.WidthSP = &widthSP
	if got := e.wideFloatOptions(node); got != "" {
		t.Errorf("one-column float options = %q, want none", got)
	}
}

// A wide float's page crosses the gutter on its own page: the pooled profile hid the
// gutter (papers5/1187, papers6/0740, papers/0209); the lower quartile of per-page dips
// finds it.
func TestTwoColumnsWithWideFloatPages(t *testing.T) {
	wide := layoutPage{Width: 612, Height: 792, Boxes: wordBoxes(49.1, 563.5, 80, 12, 55)}
	setup, ok := pageSetupFromPages([]layoutPage{twoColumnPage(), wide, wide, twoColumnPage()})
	if !ok || setup.columns != 2 {
		t.Fatalf("setup = %+v ok=%v, want two columns", setup, ok)
	}
}

// A slide holds a few dozen words: never two columns, symmetric margins, and no A4-style
// fallback on its small page.
func TestSlideIsOneColumn(t *testing.T) {
	slide := layoutPage{Width: 362.8, Height: 272.1, Boxes: wordBoxes(9.8, 226.8, 40, 20, 5)}
	setup, ok := pageSetupFromPages([]layoutPage{slide, slide, slide})
	if !ok || setup.columns != 1 || setup.left != setup.right || setup.fallback {
		t.Fatalf("setup = %+v ok=%v, want one column and symmetric margins", setup, ok)
	}
}

func TestSanityGuard(t *testing.T) {
	good := pageSetup{width: 612, height: 792, left: 54, right: 54, top: 72, bottom: 72, columns: 2, gutter: 12}
	if got := sanePageSetup(good); got != good {
		t.Errorf("a sane setup changed: %+v", got)
	}
	narrow := good
	narrow.left, narrow.right = 200, 200 // text width 0.35 of the page
	if got := sanePageSetup(narrow); !got.fallback || got.left != defaultMarginPt || got.columns != 2 {
		t.Errorf("narrow block = %+v, want default margins, columns kept", got)
	}
	lopsided := good
	lopsided.left, lopsided.right = 40, 100
	if got := sanePageSetup(lopsided); !got.fallback || got.right != defaultMarginPt {
		t.Errorf("lopsided block = %+v, want the default margins", got)
	}
	thin := good
	thin.right = 29
	if got := sanePageSetup(thin); !got.fallback || got.right != defaultMarginPt || got.left != 54 {
		t.Errorf("thin right margin = %+v, want only that side replaced", got)
	}
}

// The body pitch and the paragraph indent are read off the word boxes.
func TestLineMetrics(t *testing.T) {
	page := twoColumnPage()
	body := []layoutPage{page, page}
	if pitch := linePitch(body, 9.96); pitch < 11.8 || pitch > 12.2 {
		t.Errorf("pitch = %v, want about 12", pitch)
	}
	setup := pageSetup{width: 612, height: 792, left: 49.1, right: 48.5, columns: 2, gutter: 12, textSize: 9.96, pitch: 12, indent: 10}
	if line := setup.parLine(); !strings.HasPrefix(line, "#set par(leading: 5.45pt, spacing: 5.45pt, first-line-indent: 10pt") {
		t.Errorf("par line = %q", line)
	}
	if line := (pageSetup{textSize: 10}).parLine(); line != "" {
		t.Errorf("unmeasured setup par line = %q, want none", line)
	}
}
