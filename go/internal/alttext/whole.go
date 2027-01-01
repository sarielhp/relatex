package alttext

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/overload"
)

// wholeMarginBP is the part of the page shown around the pictures of a whole figure: the heads of its columns and rows stand there.
const wholeMarginBP = 28.0

// wideFromBP is the width of a figure that has the page's width for itself: its row heads may stand in two columns, so more is shown at its
// sides. Beside a narrower one the text of the other column may stand.
const (
	wideFromBP   = 300.0
	wideMarginBP = 60.0
)

// wholeRested is what the text of a whole figure rests on: the picture alone.
const wholeRested = "image"

var errNoPrintedFigure = errors.New("the printed place of this figure's pictures is not known, so it cannot be shown as a whole; " +
	"write its text by hand, with covers = \"figure\"")

// wholeImage renders a figure described as a whole (decision 256) as the paper prints it, with the heads around its pictures, into directory.
func wholeImage(document map[string]any, figure *figdesc.Figure, product, directory string) (string, string, error) {
	page, box, ok := printedBox(document, figure)
	pdf := productPDF(product)
	tool := command.Resolve("pdftocairo")
	if !ok || pdf == "" || tool == "" {
		return "", "", errNoPrintedFigure
	}
	dpi := min(float64(rasterDPI), rasterMaxSide*72/max(1, box[2]-box[0], box[3]-box[1]))
	x, y, width, height := cropPixels(box, dpi)
	target := filepath.Join(directory, "figure")
	number := strconv.Itoa(page)
	arguments := []string{"-png", "-singlefile", "-f", number, "-l", number, "-r", strconv.FormatFloat(dpi, 'f', -1, 64),
		"-x", strconv.Itoa(x), "-y", strconv.Itoa(y), "-W", strconv.Itoa(width), "-H", strconv.Itoa(height), pdf, target}
	if err := overload.Command(tool, arguments...).Run(); err != nil {
		return "", "", err
	}
	return target + ".png", "image/png", nil
}

// productPDF is the paper's PDF in the conversion's directory; "" when there is none, or more than one.
func productPDF(product string) string {
	entries, err := os.ReadDir(product)
	if err != nil {
		return ""
	}
	found := ""
	for _, entry := range entries {
		name := entry.Name()
		if filepath.Ext(name) != ".pdf" || strings.HasSuffix(name, "-tagged.pdf") {
			continue
		}
		if found != "" {
			return ""
		}
		found = filepath.Join(product, name)
	}
	return found
}

// printedBox is the page of the pictures of a whole figure and the box around them there with its margin: left, top, right, bottom in bp from
// the page's top-left corner.
func printedBox(document map[string]any, figure *figdesc.Figure) (int, []float64, bool) {
	if len(figure.Floats) == 0 {
		return 0, nil, false
	}
	nodes, _ := document["nodes"].(map[string]any)
	float, _ := nodes[figure.Floats[0]].(map[string]any)
	semantics, _ := float["semantics"].(map[string]any)
	at, _ := semantics["places_at"].(map[string]any)
	places, _ := semantics["places"].([]any)
	page, ok := canonjson.AsNumber(at["page"])
	if !ok || len(places) == 0 {
		return 0, nil, false
	}
	right, bottom := 0.0, 0.0
	for _, item := range places {
		place, _ := item.(map[string]any)
		right = max(right, points(place, "x_sp")+points(place, "width_sp"))
		bottom = max(bottom, points(place, "y_sp")+points(place, "height_sp"))
	}
	left, top := points(at, "x_sp"), points(at, "y_sp")
	side := wholeMarginBP
	if right >= wideFromBP {
		side = wideMarginBP
	}
	return int(page), []float64{math.Max(0, left-side), math.Max(0, top-wholeMarginBP), left + right + side, top + bottom + wholeMarginBP}, true
}

func points(fields map[string]any, name string) float64 {
	value, _ := canonjson.AsNumber(fields[name])
	return geometry.SPToBP(value)
}
