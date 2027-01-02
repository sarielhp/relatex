package figscan

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/nativetrace"
)

// letterPath is a stroked path of one segment from a to b.
func letterPath(stroke string, pen float64, a, b Point) *Node {
	return &Node{Kind: KindPath, Style: Style{Stroke: stroke, Pen: pen}, Parts: []Part{{Shape: ShapePolyline, Points: []Point{a, b}}}}
}

// TestStrokeTextNeedsManySmallStrokes: OCR runs only on a figure with no text and at least
// strokeTextMin letter-sized paths.
func TestStrokeTextNeedsManySmallStrokes(t *testing.T) {
	var nodes []*Node
	for i := range strokeTextMin {
		x := float64(i)
		nodes = append(nodes, letterPath("black", 1, Point{x, 10}, Point{x + 0.5, 11}))
	}
	if !strokeText(nodes) {
		t.Fatal("30 small strokes and no text: not read")
	}
	if strokeText(nodes[1:]) {
		t.Fatal("29 small strokes read")
	}
	withText := slices.Concat(nodes, []*Node{{Kind: KindText, Text: "x", Point: &Point{1, 1}}})
	if strokeText(withText) {
		t.Fatal("a figure with text read by OCR")
	}
}

// TestRemoveLetters: the parts inside a word's box and no larger than its letters go, in groups
// too; a curve crossing the box, a part larger than a letter and a part take refuses stay.
func TestRemoveLetters(t *testing.T) {
	letterA := letterPath("black", 1, Point{10.2, 10.2}, Point{10.6, 11})
	letterB := &Node{Kind: KindGroup, Children: []*Node{letterPath("black", 1, Point{11, 10.2}, Point{11.4, 11})}}
	crossing := letterPath("black", 1, Point{0, 10.5}, Point{30, 10.5})
	bar := letterPath("purple", 0.3, Point{11.8, 10.1}, Point{11.8, 11})
	nodes := []*Node{letterA, letterB, crossing, bar}
	box := [4]float64{10, 10, 12, 11.2}
	removed := removeLetters(&nodes, box, func(n *Node, _ Part) bool { return n.Stroke == "black" })
	if removed != 2 || len(nodes) != 2 || nodes[0] != crossing || nodes[1] != bar {
		t.Fatalf("removed %d, left %d nodes", removed, len(nodes))
	}
}

// TestTextStyles: the style of most strokes inside words is the text's; a style seen only inside a
// one-letter misreading ("t") does not count.
func TestTextStyles(t *testing.T) {
	var nodes []*Node
	for i := range 6 {
		x := 10 + float64(i)*0.5
		nodes = append(nodes, letterPath("black", 1, Point{x, 10.2}, Point{x + 0.3, 11}))
	}
	nodes = append(nodes, letterPath("purple", 0.3, Point{50, 20}, Point{50, 21}))
	// Pixels are normalized units here (the identity map).
	lines := ocrLines([]ocrWord{{text: "Total", box: [4]int{9, 10, 5, 2}}, {line: [3]int{2}, text: "t", box: [4]int{49, 19, 2, 3}}})
	styles := textStyles(nodes, lines, matrix{1, 0, 0, 1, 0, 0}, func(Part) bool { return true })
	if len(styles) != 1 || !styles[styleKey(nodes[0])] {
		t.Fatalf("styles %v", styles)
	}
	if len(nodes) != 7 {
		t.Fatal("textStyles removed strokes")
	}
}

// TestStrokeTextIDL: an IDL plot (papers3/0844) draws all its text as pen strokes; OCR reads the
// legend, the tick labels and the axis titles, the strokes under them go, and the data's error
// bars (purple, a thin pen) stay.
func TestStrokeTextIDL(t *testing.T) {
	t.Parallel()
	if command.Resolve("tesseract") == "" || command.Resolve("mutool") == "" {
		t.Skip("tesseract or mutool missing")
	}
	figure := scanCase(t, "idl-KRA_High", 1)
	var texts []string
	purple := 0
	for _, n := range flatten(figure.Nodes) {
		if n.Kind == KindText {
			texts = append(texts, n.Text)
		}
		if n.Stroke == "#a020f0" {
			purple += max(n.Count, 1)
		}
	}
	joined := strings.Join(texts, "|")
	for _, want := range []string{"Brems", "Total", "EGB", "[GeV]", "0.3", "100", "(data"} {
		if !strings.Contains(joined, want) {
			t.Errorf("labels %q lack %q", joined, want)
		}
	}
	if purple < 100 || !strings.Contains(figure.Detail, "strokes read as") {
		t.Errorf("purple strokes %d; detail %q", purple, figure.Detail)
	}
}

// TestMarkerShapes: a small ring drawn 20 times over the plot and twice inside word boxes is a
// marker; a glyph drawn only inside words is a letter.
func TestMarkerShapes(t *testing.T) {
	ring := func(x, y float64) *Node {
		return &Node{Kind: KindPath, Style: Style{Stroke: "black", Pen: 1},
			Parts: []Part{{Shape: ShapePolygon, Closed: true, Points: []Point{{x, y}, {x + 1, y}, {x + 1, y + 1}, {x, y + 1}}}}}
	}
	var nodes []*Node
	for i := range 20 {
		nodes = append(nodes, ring(30+float64(i)*2, 40))
	}
	nodes = append(nodes, ring(10.2, 10.1), ring(12.2, 10.1), letterPath("black", 1, Point{11.4, 10.1}, Point{11.8, 11}))
	markers := markerShapes(nodes, [][4]float64{{10, 10, 14, 11.5}})
	if !markers[partShape(nodes[0].Parts[0])] || markers[partShape(nodes[22].Parts[0])] {
		t.Fatalf("markers %v", markers)
	}
}

func TestStrokeTextCroppedIDL(t *testing.T) {
	t.Parallel()
	if command.Resolve("tesseract") == "" || command.Resolve("mutool") == "" {
		t.Skip("tesseract or mutool missing")
	}
	figure, err := Scan(mustRead(t, "idl-KRA_High"), 1, &Box{Y0: 275, X1: 550, Y1: 550})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, label := range figure.Labels {
		found = found || strings.Contains(label.Text, "Brems")
		if label.Point[1] < 0 || label.Point[1] > 50 || strings.Contains(label.Text, "(data") {
			t.Errorf("upper panel contains %q at %v", label.Text, label.Point)
		}
	}
	if !found {
		t.Errorf("upper panel lost its legend: %v", figure.Labels)
	}
}

func TestStrokeTextKeepsCubic(t *testing.T) {
	tree, err := nativetrace.ParseTree([]byte(`<stroke_path color="0"><moveto x="22" y="21"/><curveto x1="22" y1="80" x2="23" y2="80" x3="23" y3="21"/></stroke_path>`))
	if err != nil {
		t.Fatal(err)
	}
	r := traceReader{toBox: identity}
	figure := &Figure{Nodes: r.elements(tree.Children)}
	figure.Nodes = append(figure.Nodes, letterPath("black", 0, Point{20, 20}, Point{20, 22}))
	lines := ocrLines([]ocrWord{{text: "Total", box: [4]int{19, 19, 8, 4}}})
	strokes, labels := replaceLetters(figure, lines, identity)
	if strokes != 1 || labels != 1 || len(figure.Nodes) != 2 || figure.Nodes[0].Parts[0].Shape != ShapeCurve {
		t.Fatalf("removed %d parts for %d labels; nodes %v", strokes, labels, figure.Nodes)
	}
}

func TestStrokeTextSupportedWords(t *testing.T) {
	figure := &Figure{Nodes: []*Node{letterPath("black", 1, Point{10, 10}, Point{10, 12})}}
	for _, x := range []float64{31, 33, 35, 50, 52, 54, 56} {
		figure.Nodes = append(figure.Nodes, letterPath("black", 1, Point{x, 10}, Point{x + 1, 10}))
	}
	lines := ocrLines([]ocrWord{{text: "Total", box: [4]int{9, 9, 8, 4}}, {text: "eee", box: [4]int{30, 9, 8, 4}}})
	strokes, labels := replaceLetters(figure, lines, identity)
	if strokes != 1 || labels != 1 {
		t.Fatalf("removed %d strokes for %d labels", strokes, labels)
	}
	got := figure.Nodes[len(figure.Nodes)-1]
	if got.Text != "Total" || *got.Point != (Point{13, 11}) {
		t.Errorf("label %q at %v", got.Text, got.Point)
	}
}

func TestStrokeTextCountsSubpaths(t *testing.T) {
	n := &Node{Kind: KindPath}
	for i := range 40 {
		x := float64(2 * i)
		n.Parts = append(n.Parts, letterPath("black", 1, Point{x, 10}, Point{x + 1, 11}).Parts[0])
	}
	if !strokeText([]*Node{n}) {
		t.Error("40 letter-sized subpaths in one paint did not trigger OCR")
	}
}

// The stand-in records the requested DPI before mutool would allocate the page.
func TestStrokeTextRasterLimit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell stand-in")
	}
	dir := t.TempDir()
	t.Setenv("RELATEX_RUNS_DIR", dir)
	t.Setenv("DPI_FILE", filepath.Join(dir, "dpi"))
	tool := filepath.Join(dir, "mutool")
	script := `#!/bin/sh
while [ "$#" -gt 0 ]; do
	if [ "$1" = -r ]; then echo "$2" > "$DPI_FILE"; fi
	shift
done
exit 1
`
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELATEX_MUTOOL", tool)
	t.Setenv("RELATEX_TESSERACT", tool)
	page := Box{X1: 14400, Y1: 14400}
	f := readTrace(&nativetrace.Node{}, 1, page, page, page)
	for i := range strokeTextMin {
		x := float64(i)
		f.Nodes = append(f.Nodes, letterPath("black", 1, Point{x, 10}, Point{x + 1, 11}))
	}
	readStrokeText(nil, 1, f)
	data, err := os.ReadFile(os.Getenv("DPI_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	dpi, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
	if err != nil || dpi <= 0 || math.Ceil(page.Width()*dpi/72) > 3072 {
		t.Errorf("requested DPI %q for a 14400 pt page", data)
	}
}

// The centre half of a capped page starts one quarter of the raster into both axes.
// Both the device bounds and the PDF's page box have nonzero origins.
func TestStrokeRasterCropTransform(t *testing.T) {
	pdfBox := Box{100, 200, 14500, 14600}
	bounds := Box{20, 30, 14420, 14430}
	view := Box{3700, 3800, 10900, 11000}
	f := readTrace(&nativetrace.Node{}, 1, pdfBox, bounds, view)
	r := strokeRasterFor(f)
	if r.crop != image.Rect(768, 768, 2304, 2304) {
		t.Fatalf("crop %v", r.crop)
	}
	if top, bottom := roundPoint(r.toBox.apply(0, 0)), roundPoint(r.toBox.apply(1536, 1536)); top != (Point{0, 100}) || bottom != (Point{100, 0}) {
		t.Errorf("crop spans %v to %v", top, bottom)
	}
}
