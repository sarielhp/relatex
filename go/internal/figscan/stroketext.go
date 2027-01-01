package figscan

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"unicode"

	"github.com/sarielhp/relatex/internal/command"
)

// Text drawn as pen strokes (IDL, SuperMongo): a traced figure with no text and many small strokes
// is rendered and read by OCR; the strokes inside a word OCR read become that word's label.
const (
	// strokeTextMin is how many small strokes a figure without text needs before it is read.
	strokeTextMin = 30
	// letterSize is the largest side (normalized units) of a stroke that may be part of a letter.
	letterSize = 3.0
	// letterSlack: a stroke of a word is at most this many times the word's letter height, and the
	// word's box is widened by letterPad of it on each side.
	letterSlack = 1.5
	letterPad   = 0.25
	// shapeStep is the size step (normalized units) of partShape.
	shapeStep = 0.2
	// textStyleShare is the least share of the strokes in words a style needs to be a text style.
	textStyleShare = 0.1
	// strokeDPI renders the page for OCR; the longer side gets at least strokePixels pixels.
	strokeDPI    = 200
	strokePixels = 1500
	maxStrokeDPI = 600
	// maxStrokePixels bounds both the page raster and each rotated OCR pass.
	maxStrokePixels = 3072
)

// readStrokeText replaces the strokes that draw the words OCR reads in a traced figure without text
// by labels marked as read by OCR. Without mutool or tesseract the figure is left as it is; when the
// render or OCR fails, its detail says why.
func readStrokeText(pdf []byte, page int, figure *Figure) {
	if figure.Source != SourceTrace || !strokeText(figure.Nodes) {
		return
	}
	mutool, tesseract := command.Resolve("mutool"), command.Resolve("tesseract")
	// Without tesseract the figure keeps its strokes, as a picture keeps no text (ScanPicture).
	if mutool == "" || tesseract == "" {
		return
	}
	raster := strokeRasterFor(figure)
	words, err := raster.words(mutool, tesseract, pdf, page)
	if err != nil {
		figure.Detail += "; text drawn as strokes unread: " + err.Error()
		return
	}
	var lines []ocrLine
	for _, line := range ocrLines(words) {
		// A word ("Brems") or a number ("0.3", "5"); "On" and "Tw" are what OCR makes of a sideways plot's marks.
		if wordLike(line.text) || digits(line.text) > 0 {
			lines = append(lines, line)
		}
	}
	strokes, labels := replaceLetters(figure, lines, raster.toBox)
	if strokes == 0 {
		return
	}
	figure.Detail += fmt.Sprintf("; %d strokes read as %d labels by OCR (tesseract, words of confidence %d or more)",
		strokes, labels, ocrConfidence)
}

// replaceLetters takes out the strokes of the words of lines (pixel boxes mapped by toBox) and adds
// each line that lost a stroke as a label; it returns the strokes taken and the labels added.
func replaceLetters(figure *Figure, lines []ocrLine, toBox matrix) (strokes, labels int) {
	var boxes [][4]float64
	for _, line := range lines {
		for _, word := range line.words {
			boxes = append(boxes, normalizedBox(word.corners(), toBox))
		}
	}
	markers := markerShapes(figure.Nodes, boxes)
	letter := func(part Part) bool { return !markers[partShape(part)] }
	styles := textStyles(figure.Nodes, lines, toBox, letter)
	take := func(n *Node, part Part) bool { return styles[styleKey(n)] && letter(part) }
	for _, line := range lines {
		removed := 0
		var supported ocrLine
		for _, word := range line.words {
			if count := removeLetters(&figure.Nodes, normalizedBox(word.corners(), toBox), take); count > 0 {
				removed += count
				supported.add(word)
			}
		}
		if removed == 0 {
			continue
		}
		strokes, labels = strokes+removed, labels+1
		note := ocrNote
		if line.vertical {
			note = ocrVerticalNote
		}
		box := normalizedBox(supported.box, toBox)
		center := roundPoint(Point{(box[0] + box[2]) / 2, (box[1] + box[3]) / 2})
		figure.Nodes = append(figure.Nodes, &Node{Kind: KindText, Text: supported.text, PrintedNote: note, Point: &center})
	}
	return strokes, labels
}

// markerShapes are the letter-sized outlines (partShape) drawn more often outside the word boxes
// than inside them: a marker repeated over the plot (a dot's outline, a tick), not a letter, even
// where OCR reads a cluster of them as a word ("eee").
func markerShapes(nodes []*Node, boxes [][4]float64) map[string]bool {
	in, out := map[string]int{}, map[string]int{}
	for _, n := range flatten(nodes) {
		if n.Kind != KindPath || n.Count > 0 {
			continue
		}
		for _, part := range n.Parts {
			box, ok := partBounds(part)
			if !ok || size(box) > letterSize {
				continue
			}
			if insideAny(box, boxes) {
				in[partShape(part)]++
			} else {
				out[partShape(part)]++
			}
		}
	}
	markers := map[string]bool{}
	for key, count := range out {
		if count > in[key] {
			markers[key] = true
		}
	}
	return markers
}

// partShape is what alike drawings of one glyph or one marker share: the part's kind, whether it
// is closed, its point count and its size to shapeStep units.
func partShape(part Part) string {
	box, ok := partBounds(part)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%s|%t|%d|%.0f|%.0f", part.Shape, part.Closed, len(part.Points), (box[2]-box[0])/shapeStep, (box[3]-box[1])/shapeStep)
}

func insideAny(inner [4]float64, boxes [][4]float64) bool {
	for _, box := range boxes {
		if inside(inner, box) {
			return true
		}
	}
	return false
}

// strokeText says whether a figure draws its text as strokes: no text node and at least
// strokeTextMin path parts no larger than a letter.
func strokeText(nodes []*Node) bool {
	small := 0
	for _, n := range flatten(nodes) {
		switch {
		case n.Kind == KindText:
			return false
		case n.Kind == KindPath && n.Count == 0:
			for _, part := range n.Parts {
				if box, ok := partBounds(part); ok && size(box) <= letterSize {
					small++
				}
			}
		}
	}
	return small >= strokeTextMin
}

// textStyles are the styles (stroke, pen, fill) the text is drawn in: those of at least
// textStyleShare of the letter-sized strokes inside the boxes of words (three characters, two of
// them letters) and numbers (two digits). A mark OCR misreads as a word ("tt" for two error bars)
// is drawn in a data style and stays.
func textStyles(nodes []*Node, lines []ocrLine, toBox matrix, letter func(Part) bool) map[string]bool {
	votes, total := map[string]int{}, 0
	for _, line := range lines {
		if !wordLike(line.text) && digits(line.text) < 2 {
			continue
		}
		for _, word := range line.words {
			removeLetters(&nodes, normalizedBox(word.corners(), toBox), func(n *Node, part Part) bool {
				if !letter(part) {
					return false
				}
				votes[styleKey(n)]++
				total++
				return false
			})
		}
	}
	styles := map[string]bool{}
	for key, count := range votes {
		if float64(count) >= textStyleShare*float64(total) {
			styles[key] = true
		}
	}
	return styles
}

func styleKey(n *Node) string { return fmt.Sprintf("%s|%g|%s", n.Stroke, n.Pen, n.Fill) }

func digits(text string) int {
	count := 0
	for _, r := range text {
		if unicode.IsDigit(r) {
			count++
		}
	}
	return count
}

func size(box [4]float64) float64 { return max(box[2]-box[0], box[3]-box[1]) }

// strokeRaster maps the cropped OCR pixels to the figure at the resolution passed to mutool.
type strokeRaster struct {
	dpi   float64
	crop  image.Rectangle
	toBox matrix
}

func strokeRasterFor(f *Figure) strokeRaster {
	page, view := f.rasterPage, f.box
	side := max(page.Width(), page.Height())
	dpi := min(maxStrokeDPI, max(strokeDPI, strokePixels*72/side), maxStrokePixels*72/side)
	scale := dpi / 72
	pixel := func(v float64) int { return int(max(0, min(maxStrokePixels, v))) }
	crop := image.Rect(pixel(math.Floor((view.X0-page.X0)*scale)), pixel(math.Floor((page.Y1-view.Y1)*scale)),
		pixel(math.Ceil((view.X1-page.X0)*scale)), pixel(math.Ceil((page.Y1-view.Y0)*scale)))
	toPDF := matrix{1 / scale, 0, 0, -1 / scale, page.X0 + float64(crop.Min.X)/scale, page.Y1 - float64(crop.Min.Y)/scale}
	return strokeRaster{dpi: dpi, crop: crop, toBox: toPDF.then(view.normalizer())}
}

// words renders one bounded page and passes only the requested view to all three OCR passes.
func (r strokeRaster) words(mutool, tesseract string, pdf []byte, page int) ([]ocrWord, error) {
	if r.crop.Empty() {
		return nil, nil
	}
	dir := command.Scratch("figscan-strokes-")
	defer func() { _ = os.RemoveAll(dir) }()
	path, target := filepath.Join(dir, "figure.pdf"), filepath.Join(dir, "page.png")
	if err := os.WriteFile(path, pdf, 0o600); err != nil {
		return nil, err
	}
	limit := strconv.Itoa(maxStrokePixels)
	if _, err := runMutool(mutool, "draw", "-q", "-r", strconv.FormatFloat(r.dpi, 'f', -1, 64),
		"-w", limit, "-h", limit, "-o", target, path, strconv.Itoa(page)); err != nil {
		return nil, err
	}
	file, err := os.Open(target)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	picture, err := png.Decode(file)
	if err != nil {
		return nil, err
	}
	view := r.crop.Intersect(picture.Bounds())
	if view.Empty() {
		return nil, nil
	}
	if view != picture.Bounds() {
		cropped := image.NewRGBA(image.Rect(0, 0, view.Dx(), view.Dy()))
		draw.Draw(cropped, cropped.Bounds(), picture, view.Min, draw.Src)
		picture = cropped
	}
	return readWords(tesseract, picture)
}

// normalizedBox is a word's or a line's pixel box (left, top, right, bottom) in normalized units, widened by
// letterPad of its letter height (its shorter side) on each side.
func normalizedBox(pixels [4]int, toBox matrix) [4]float64 {
	a := toBox.apply(float64(pixels[0]), float64(pixels[1]))
	b := toBox.apply(float64(pixels[2]), float64(pixels[3]))
	box := [4]float64{min(a[0], b[0]), min(a[1], b[1]), max(a[0], b[0]), max(a[1], b[1])}
	pad := float64(letterPad * min(box[2]-box[0], box[3]-box[1]))
	return [4]float64{box[0] - pad, box[1] - pad, box[2] + pad, box[3] + pad}
}

// removeLetters takes out of nodes every path part that lies inside box, is no larger than a
// letter of it and that take allows, drops the paths and groups left empty, and returns how many parts it took.
func removeLetters(nodes *[]*Node, box [4]float64, take func(*Node, Part) bool) int {
	letter := letterSlack * min(box[2]-box[0], box[3]-box[1]) / (1 + 2*letterPad)
	removed := 0
	kept := (*nodes)[:0]
	for _, n := range *nodes {
		switch {
		case n.Kind == KindGroup && n.Count == 0:
			removed += removeLetters(&n.Children, box, take)
			if len(n.Children) == 0 {
				continue
			}
		case n.Kind == KindPath && n.Count == 0:
			removed += removeWordParts(n, box, letter, take)
			if len(n.Parts) == 0 {
				continue
			}
		}
		kept = append(kept, n)
	}
	*nodes = kept
	return removed
}

func removeWordParts(n *Node, box [4]float64, letter float64, take func(*Node, Part) bool) int {
	kept := n.Parts[:0]
	for _, part := range n.Parts {
		b, ok := partBounds(part)
		if ok && inside(b, box) && size(b) <= letter && take(n, part) {
			continue
		}
		kept = append(kept, part)
	}
	removed := len(n.Parts) - len(kept)
	n.Parts = kept
	return removed
}

func inside(inner, outer [4]float64) bool {
	return inner[0] >= outer[0] && inner[1] >= outer[1] && inner[2] <= outer[2] && inner[3] <= outer[3]
}
