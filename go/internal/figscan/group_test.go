package figscan

import (
	"fmt"
	"strings"
	"testing"
)

// finishedIpe reads an Ipe page of body on a 100 x 100 box and finishes it; long adds that many
// distinct long lines, to put the figure over the size rule's budget before the loose grouping.
func finishedIpe(t *testing.T, body string, long int) string {
	t.Helper()
	return groupedIpe(t, body, long, "").Text()
}

func groupedIpe(t *testing.T, body string, long int, sheet string) *Figure {
	t.Helper()
	var b strings.Builder
	b.WriteString(`<ipe version="70010">`)
	b.WriteString(sheet)
	b.WriteString(`<page>`)
	b.WriteString(body)
	for i := range long {
		fmt.Fprintf(&b, `<path stroke="black">0 %d m %d %d l</path>`, 50+i, 20+i, 50+i)
	}
	b.WriteString(`</page></ipe>`)
	figure, err := readIpe([]byte(b.String()), 1, 0, Box{X1: 100, Y1: 100})
	if err != nil {
		t.Fatal(err)
	}
	return finished(figure, figure.box)
}

// crosses draws n small crosses of two strokes and n small open "v" strokes.
func crosses(n int) string {
	var b strings.Builder
	for i := range n {
		x := 10 * i
		fmt.Fprintf(&b, `<path stroke="red">%d 10 m %d 12 l %d 12 m %d 10 l</path>`, x, x+2, x, x+2)
		fmt.Fprintf(&b, `<path stroke="blue">%d 20 m %d 18 l %d 20 l</path>`, x, x+1, x+2)
	}
	return b.String()
}

// TestLooseGroupingUnderBudget: a figure within the budget keeps its small open and two-part
// shapes one by one (an arrowhead, a legend swatch say where they are drawn).
func TestLooseGroupingUnderBudget(t *testing.T) {
	text := finishedIpe(t, crosses(5), 0)
	if strings.Contains(text, "alike") {
		t.Errorf("grouped under the budget:\n%s", text)
	}
}

// TestLooseGroupingOverBudget: over the budget, alike crosses of two strokes and alike open marks
// are runs, so they are counted instead of cut.
func TestLooseGroupingOverBudget(t *testing.T) {
	text := finishedIpe(t, crosses(5), 36)
	for _, want := range []string{"5 alike small 2-part marks; stroke red", "5 alike small open polylines; stroke blue"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
}

// squares draws per colour count small filled squares, colour i a shade of red.
func squares(colours, count int) string {
	var b strings.Builder
	for c := range colours {
		for i := range count {
			x, y := 3*i, 3*c
			fmt.Fprintf(&b, `<path fill="%.3f 0 0">%d %d m %d %d l %d %d l %d %d l h</path>`,
				float64(c+1)/float64(colours), x, y, x+1, y, x+1, y+1, x, y+1)
		}
	}
	return b.String()
}

// TestColourMappedRun: over the budget, alike markers in more than maxSeries colours are one run
// naming its colour count, most frequent colours and darkest and lightest; in fewer colours (a
// plot's series) they stay one run per colour while the crosses beside them group loosely.
func TestColourMappedRun(t *testing.T) {
	text := finishedIpe(t, squares(20, 2), 36)
	want := "40 alike small polygons (in 20 colours, most often #0d0000, #1a0000, #260000, #330000, darkest #0d0000, lightest #ff0000); fill various"
	if !strings.Contains(text, want) {
		t.Errorf("missing %q in\n%s", want, text)
	}
	text = finishedIpe(t, squares(maxSeries, 3)+crosses(5), 20)
	if strings.Contains(text, "colours") || strings.Count(text, "3 alike small polygons") != maxSeries || !strings.Contains(text, "2-part marks") {
		t.Errorf("series merged:\n%s", text)
	}
}

// TestColourContrast reads the colour names figscan writes.
func TestColourContrast(t *testing.T) {
	black, _ := colourContrast("black")
	gray, _ := colourContrast("gray 50%")
	red, _ := colourContrast("#ff0000")
	white, _ := colourContrast("white")
	if !(black > gray && gray > white && black > red && red > white) {
		t.Errorf("black %g gray %g red %g white %g", black, gray, red, white)
	}
	if _, ok := colourContrast("navy"); ok {
		t.Error("read an Ipe colour name")
	}
}

// colouredDisks uses one named black and twelve shades of red.
func colouredDisks(pos func(int) int) string {
	var b strings.Builder
	for i := range 13 {
		colour := "ink"
		if i > 0 {
			colour = fmt.Sprintf("%.8f 0 0", float64(0x65+i)/255)
		}
		fmt.Fprintf(&b, `<use name="mark/disk(sx)" stroke="%s" pos="%d 20"/>`, colour, pos(i))
	}
	return b.String()
}

const inkSheet = `<ipestyle><color name="ink" value="0"/></ipestyle>`

func diskRun(t *testing.T, f *Figure) *Node {
	t.Helper()
	for _, n := range f.Nodes {
		if n.Shape == "disk" && n.Count != 0 {
			return n
		}
	}
	t.Fatalf("no disk run in %s", f.Text())
	return nil
}

func TestRunColoursAfterFiltering(t *testing.T) {
	tests := []struct {
		name, labels  string
		other, legend int
	}{
		{"clip", "", 110, 0},
		{"legend", `<text pos="80 20">apples</text><text pos="80 25">pears</text>`, 76, 12},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			disks := colouredDisks(func(i int) int {
				if i == 0 {
					return 20
				}
				return tc.other
			})
			n := diskRun(t, groupedIpe(t, disks+tc.labels, 28, inkSheet))
			if n.Count != 1 || n.Legend != tc.legend || n.Stroke != "ink" || n.ColourCount != 0 || len(n.Colours)+len(n.ColourRange) != 0 {
				t.Errorf("surviving disk: %+v", n)
			}
		})
	}
}

func TestRunCoincidentColours(t *testing.T) {
	body := colouredDisks(func(int) int { return 20 }) + `<use name="mark/disk(sx)" stroke="ink" pos="20 20"/>`
	n := diskRun(t, groupedIpe(t, body, 28, inkSheet))
	if n.Count != 14 || n.Positions != 1 || len(n.Members) != 1 || n.Members[0] != (Point{20, 20}) || len(n.Colours) == 0 || n.Colours[0] != "ink" {
		t.Fatalf("coincident disks: %+v", n)
	}
	if n.weights[0] != 14 || len(n.Fits) != 0 {
		t.Errorf("one place with weights %v has fits %v", n.weights, n.Fits)
	}
}

func TestRunArcCentres(t *testing.T) {
	var arcs strings.Builder
	for _, y := range []int{10, 20, 30} {
		fmt.Fprintf(&arcs, `<path stroke="black">90 %d m 80 0 0 80 10 %d 89.975 %d a</path>`, y, y, y+2)
	}
	f := groupedIpe(t, arcs.String(), 38, "")
	for _, n := range f.Nodes {
		if n.Count == 3 && n.Shape == "small open arc" {
			if *n.Box != ([4]float64{90, 11, 90, 31}) {
				t.Errorf("arc centres span %v", *n.Box)
			}
			return
		}
	}
	t.Fatal("three translated short arcs did not group")
}

func TestLooseOutlineOrientation(t *testing.T) {
	for _, tc := range []struct{ name, a, b string }{
		{"chevrons", "0 0 m 1 2 l 2 0 l", "0 2 m 1 0 l 2 2 l"},
		{"multipart", "0 0 m 2 0 l 0 1 m 0 2 l", "0 0 m 2 0 l 2 1 m 2 2 l"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`<path>%s</path><path matrix="1 0 0 1 10 0">%s</path><path matrix="1 0 0 1 20 0">%s</path>`, tc.a, tc.a, tc.b)
			if text := finishedIpe(t, body, 38); strings.Contains(text, "alike") {
				t.Errorf("different outlines grouped:\n%s", text)
			}
		})
	}
}

func TestLooseRoundedOutlines(t *testing.T) {
	// The third chevron is drawn backwards. The translations and small
	// differences in its vertices leave the same half-unit outline.
	body := `<path stroke="blue">1 1 m 2 2.93 l 3 1 l</path>
		<path stroke="blue">11.06 1 m 12 3.08 l 13 1 l</path>
		<path stroke="blue">23 1 m 22.07 3 l 21 1 l</path>`
	if got := finishedIpe(t, body, 38); !strings.Contains(got, "3 alike small open polylines") {
		t.Errorf("rounded chevrons split:\n%s", got)
	}
}

// Fig15 normally fits the strict budget. Its blue markers also occur at a
// range of subpixel offsets, as in a larger scatter that needs loose grouping.
func TestLooseTraceScatter(t *testing.T) {
	pdf := mustRead(t, "matplotlib-scatter-Fig15")
	f, err := traceFigure(pdf, parsePDF(pdf), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range flatten(collapse(f.Nodes, true)) {
		if n.Shape == "small ellipse" && n.Fill == "#1f77b4" && n.Count == 386 {
			return
		}
	}
	t.Fatal("translated blue ellipses did not form one run of 386")
}

func TestLooseOutlineEdges(t *testing.T) {
	// A square and a bow tie visit the same four corners in different order.
	body := `<path>0 0 m 2 0 l 2 2 l 0 2 l h</path>
		<path>10 0 m 12 0 l 12 2 l 10 2 l h</path>
		<path>20 0 m 22 2 l 20 2 l 22 0 l h</path>`
	if got := finishedIpe(t, body, 40); strings.Contains(got, "alike") {
		t.Errorf("different edges grouped:\n%s", got)
	}
}

func TestRunStrokeColours(t *testing.T) {
	body := strings.ReplaceAll(squares(13, 1), `<path fill=`, `<path fill="white" stroke=`)
	f := groupedIpe(t, body, 28, "")
	for _, n := range f.Nodes {
		if n.Count == 13 && n.ColourCount == 13 && n.Stroke == "various" && n.Fill == "white" && f.Shown == f.Total {
			return
		}
	}
	t.Errorf("outline colours: %s", f.Text())
}

func TestRunNamedColourRange(t *testing.T) {
	body := colouredDisks(func(i int) int { return 20 + i })
	n := diskRun(t, groupedIpe(t, body, 28, inkSheet))
	if len(n.ColourRange) != 2 || n.ColourRange[0] != "ink" || n.ColourRange[1] != "#710000" {
		t.Errorf("range %v", n.ColourRange)
	}
	n = diskRun(t, groupedIpe(t, body, 28, ""))
	if len(n.ColourRange) != 0 {
		t.Errorf("range with unknown ink: %v", n.ColourRange)
	}
}
