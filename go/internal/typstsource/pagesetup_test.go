package typstsource

import (
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/typstfloats"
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
func twoColumnPage() pagesetup.LayoutPage {
	boxes := [][4]float64{}
	boxes = append(boxes, wordBoxes(49.1, 300, 80, 12, 55)...)
	boxes = append(boxes, wordBoxes(312.3, 563.5, 80, 12, 55)...)
	return pagesetup.LayoutPage{Width: 612, Height: 792, Boxes: boxes}
}

// oneColumnPage is papers/0089's letter page: 612x792, text block 90..522, one column.
func oneColumnPage() pagesetup.LayoutPage {
	return pagesetup.LayoutPage{Width: 612, Height: 792, Boxes: wordBoxes(90.2, 522.6, 100, 13, 45)}
}

func TestPageSetupFromTwoColumnPages(t *testing.T) {
	// A title page first (full width), then body pages: the derivation skips page 1.
	title := pagesetup.LayoutPage{Width: 612, Height: 792, Boxes: wordBoxes(49.1, 563.5, 120, 20, 3)}
	setup, ok := pagesetup.SetupFromPages([]pagesetup.LayoutPage{title, twoColumnPage(), twoColumnPage()})
	if !ok {
		t.Fatal("no setup derived")
	}
	if setup.Width != 612 || setup.Height != 792 {
		t.Errorf("page = %v x %v, want the letter page", setup.Width, setup.Height)
	}
	if setup.Columns != 2 {
		t.Errorf("columns = %d, want 2 (left %.1f right %.1f gutter %.1f)", setup.Columns, setup.Left, setup.Right, setup.Gutter)
	}
	if setup.Gutter < 10 || setup.Gutter > 20 {
		t.Errorf("gutter = %.1f, want about the recorded 12.24pt columnsep", setup.Gutter)
	}
	if got := setup.TextWidthPt(); got < 510 || got > 519 {
		t.Errorf("text width = %.1f, want about 514.4pt", got)
	}
	if lines := setup.PageLines(); !strings.Contains(lines[0], "columns: 2") || !strings.Contains(lines[1], "#set columns(gutter:") {
		t.Errorf("page lines = %v", lines)
	}
}

func TestPageSetupFromOneColumnPages(t *testing.T) {
	setup, ok := pagesetup.SetupFromPages([]pagesetup.LayoutPage{oneColumnPage(), oneColumnPage()})
	if !ok {
		t.Fatal("no setup derived")
	}
	// Only two pages: both are read (there is no body page to skip to).
	if setup.Columns != 1 {
		t.Errorf("columns = %d, want 1", setup.Columns)
	}
	if setup.Left < 85 || setup.Left > 95 {
		t.Errorf("left margin = %.1f, want about 90.2pt", setup.Left)
	}
}

// A sparse last page (a short paper's ending) must not pull the extent in: only full
// pages are read.
func TestPageSetupIgnoresSparsePages(t *testing.T) {
	sparse := pagesetup.LayoutPage{Width: 612, Height: 792, Boxes: wordBoxes(300, 380, 300, 12, 3)}
	setup, ok := pagesetup.SetupFromPages([]pagesetup.LayoutPage{twoColumnPage(), twoColumnPage(), sparse})
	if !ok || setup.Columns != 2 {
		t.Fatalf("setup = %+v ok=%v, want the two-column derivation", setup, ok)
	}
	if setup.Left < 40 || setup.Left > 60 {
		t.Errorf("left margin = %.1f, want about 49.1pt (the sparse page's 300pt must not count)", setup.Left)
	}
}

func TestPageSetupDefaultsWithoutLayout(t *testing.T) {
	setup := pagesetup.DerivePageSetup(nil, pagesetup.LayoutData{})
	if setup.Width != pagesetup.DefaultPageWidthPt || setup.Left != pagesetup.DefaultMarginPt || setup.Columns != 1 {
		t.Errorf("default setup = %+v", setup)
	}
	if setup.TextSize != pagesetup.DefaultTextSizePt {
		t.Errorf("default text size = %v, want Typst's 11pt", setup.TextSize)
	}
}

// pagesetup.DocumentTextSize: the normalsize is the size most characters are set in, as recorded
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
	if got := pagesetup.DocumentTextSize(doc); got != 10.91 {
		t.Errorf("text size = %v, want 10.91pt (10.95 TeX pt in bp)", got)
	}
	setup := pagesetup.DerivePageSetup(doc, pagesetup.LayoutData{})
	if line := setup.TextLine(false, "", ""); line != "#set text(size: 10.91pt)" {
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
	data := pagesetup.LayoutPages(layout)
	if len(data.First) != 1 || len(data.First[0].Boxes) != len(page.Boxes) {
		t.Fatalf("inline pages = %d pages, %d boxes", len(data.First), len(data.First[0].Boxes))
	}
	setup := pagesetup.DerivePageSetup(nil, data)
	if setup.Columns != 2 {
		t.Errorf("columns from inline layout = %d, want 2", setup.Columns)
	}
}

func TestWideFloatOptions(t *testing.T) {
	widthSP := int64(516 * 65536)
	image := &paperdoc.Span{Type: "image", WidthSP: &widthSP}
	node := &paperdoc.Node{ID: "f1", Type: "figure_float", Children: []string{"p1"}}
	para := &paperdoc.Node{ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{image}}
	e := hosted(core.DocFacts{Nodes: map[string]*paperdoc.Node{"f1": node, "p1": para}}, &testWriter{})
	e.ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Columns: 2, Gutter: 12}
	if got := typstfloats.WideFloatOptions(e.ctx, node); !strings.Contains(got, `scope: "parent"`) {
		t.Errorf("wide float options = %q, want a parent-scope placement", got)
	}
	narrowSP := int64(200 * 65536)
	image.WidthSP = &narrowSP
	if got := typstfloats.WideFloatOptions(e.ctx, node); got != "" {
		t.Errorf("column float options = %q, want none", got)
	}
	e.ctx.Page.Columns = 1
	image.WidthSP = &widthSP
	if got := typstfloats.WideFloatOptions(e.ctx, node); got != "" {
		t.Errorf("one-column float options = %q, want none", got)
	}
}

// A wide float's page crosses the gutter on its own page: the pooled profile hid the
// gutter (papers5/1187, papers6/0740, papers/0209); the lower quartile of per-page dips
// finds it.
func TestTwoColumnsWithWideFloatPages(t *testing.T) {
	wide := pagesetup.LayoutPage{Width: 612, Height: 792, Boxes: wordBoxes(49.1, 563.5, 80, 12, 55)}
	setup, ok := pagesetup.SetupFromPages([]pagesetup.LayoutPage{twoColumnPage(), wide, wide, twoColumnPage()})
	if !ok || setup.Columns != 2 {
		t.Fatalf("setup = %+v ok=%v, want two columns", setup, ok)
	}
}

// A slide holds a few dozen words: never two columns, its recorded side margins, and no
// A4-style fallback on its small page.
func TestSlideIsOneColumn(t *testing.T) {
	slide := pagesetup.LayoutPage{Width: 362.8, Height: 272.1, Boxes: wordBoxes(9.8, 226.8, 40, 20, 5)}
	setup, ok := pagesetup.SetupFromPages([]pagesetup.LayoutPage{slide, slide, slide})
	if !ok || setup.Columns != 1 || setup.TwoSided || setup.Fallback ||
		math.Abs(setup.Left-9.8) > 0.01 || math.Abs(setup.Right-136.0) > 0.01 {
		t.Fatalf("setup = %+v ok=%v, want one column with recorded margins 9.8/136", setup, ok)
	}
}

func TestSanityGuard(t *testing.T) {
	good := pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 72, Bottom: 72, Columns: 2, Gutter: 12}
	if got := pagesetup.SanePageSetup(good); !reflect.DeepEqual(got, good) {
		t.Errorf("a sane setup changed: %+v", got)
	}
	narrow := good
	narrow.Left, narrow.Right = 200, 200 // text width 0.35 of the page
	if got := pagesetup.SanePageSetup(narrow); !got.Fallback || got.Left != pagesetup.DefaultMarginPt || got.Columns != 2 {
		t.Errorf("narrow block = %+v, want default margins, columns kept", got)
	}
	lopsided := good
	lopsided.Left, lopsided.Right = 40, 100
	if got := pagesetup.SanePageSetup(lopsided); !got.Fallback || got.Right != pagesetup.DefaultMarginPt {
		t.Errorf("lopsided block = %+v, want the default margins", got)
	}
	thin := good
	thin.Right = 29
	if got := pagesetup.SanePageSetup(thin); !got.Fallback || got.Right != pagesetup.DefaultMarginPt || got.Left != 54 {
		t.Errorf("thin right margin = %+v, want only that side replaced", got)
	}
	small := pagesetup.PageSetup{Width: 360, Height: 576, Left: 31.17, Right: 29.9, Top: 46.69, Bottom: 47.62, Columns: 1}
	if got := pagesetup.SanePageSetup(small); !reflect.DeepEqual(got, small) {
		t.Errorf("the margins of a small page (books/0014) changed: %+v", got)
	}
}

// The body pitch and the paragraph indent are read off the word boxes.
func TestLineMetrics(t *testing.T) {
	page := twoColumnPage()
	body := []pagesetup.LayoutPage{page, page}
	if pitch := pagesetup.LinePitch(body, 9.96); pitch < 11.8 || pitch > 12.2 {
		t.Errorf("pitch = %v, want about 12", pitch)
	}
	setup := pagesetup.PageSetup{Width: 612, Height: 792, Left: 49.1, Right: 48.5, Columns: 2, Gutter: 12, TextSize: 9.96, Pitch: 12, Indent: 10}
	if line := setup.ParLine(); !strings.HasPrefix(line, "#set par(leading: 5.45pt, spacing: 5.45pt, first-line-indent: 10pt") {
		t.Errorf("par line = %q", line)
	}
	skip := 5.5
	setup.Indent, setup.ParSkip = 0, &skip
	if line := setup.ParLine(); line != "#set par(leading: 5.45pt, spacing: 10.95pt)" {
		t.Errorf("par line with a parskip = %q", line)
	}
	preamble, err := os.ReadFile("../../../lib/relatex/typst_source_preamble.typ")
	if err != nil {
		t.Fatal(err)
	}
	usual := string(preamble)
	if room := setup.RoomIn(usual); room != usual {
		t.Error("lines at the usual distance keep the usual room")
	}
	setup.Pitch = 18
	if room := setup.RoomIn(usual); !strings.Contains(room, "#let ltd-room = 1.8em\n") {
		t.Error("lines further apart leave more room about a display")
	}
	if line := (pagesetup.PageSetup{TextSize: 10}).ParLine(); line != "" {
		t.Errorf("unmeasured setup par line = %q, want none", line)
	}
}
