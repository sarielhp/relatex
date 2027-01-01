package a11ylint

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	runtimetools "github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/overload"
	"github.com/sarielhp/relatex/internal/sourcemap"
)

// CropResolution is the resolution, in pixels per inch, of the review page's PDF crops.
const CropResolution = 110

// CropPadding is how far, in PDF points, a crop reaches past the item's words.
const CropPadding = 12.0

// MaxCrops bounds the crops one review page build renders; the rest are listed without one. A book has
// hundreds of items (the author's book: 457, about a minute per 200 crops), so the bound covers a book.
const MaxCrops = 1000

// cropLookahead is how many source lines below an item's line the search for its words may go
// (a \includegraphics line has no words; its caption begins on the next line or soon after).
const cropLookahead = 3

// cropRun is how many consecutive source lines of words one crop gathers once it finds them.
const cropRun = 8

// cropTimeout bounds one external crop program (decision 037: a page build must not hang).
const cropTimeout = 20 * time.Second

// Box is a rectangle in PDF points, top-left origin, x0 <= x1 and y0 <= y1.
type Box struct {
	MinX, MinY, MaxX, MaxY float64
}

// PixelRegion is the same rectangle in output pixels at CropResolution.
type PixelRegion struct {
	X, Y, Width, Height int
}

// Crop is the part of one PDF page a review item concerns: the item's index in the page's item
// list, its page number, its padded box in PDF points and the PNG file name it is written as.
type Crop struct {
	Item int
	Page int
	Box  Box
	PNG  string
	pdf  string // the export's ordinary PDF, the pages the reader sees
	// region is Box at CropResolution, the pixel rectangle pdftocairo crops.
	region PixelRegion
}

// Renderer draws one page region of a PDF to a PNG file.
type Renderer interface {
	Render(pdf, output string, page int, region PixelRegion) error
}

// Poppler is the pdftocairo renderer (poppler is an allowed external program).
type Poppler struct{}

// Render runs pdftocairo for one page and one region, without a shell, with a list of
// arguments, under a cropTimeout. The caller lowers this process's priority first, so the
// program inherits it (go/internal/cli's lowerPriority, as relatex synctex does).
func (Poppler) Render(pdf, output string, page int, region PixelRegion) error {
	ctx, cancel := overload.WithRunningTime(context.Background(), cropTimeout)
	defer cancel()
	// -singlefile without the extension writes exactly output's .png.
	base := strings.TrimSuffix(output, ".png")
	arguments := []string{"-png", "-r", strconv.Itoa(CropResolution),
		"-x", strconv.Itoa(region.X), "-y", strconv.Itoa(region.Y),
		"-W", strconv.Itoa(region.Width), "-H", strconv.Itoa(region.Height),
		"-f", strconv.Itoa(page), "-l", strconv.Itoa(page), "-singlefile", pdf, base}
	tool := runtimetools.Resolve("pdftocairo")
	if tool == "" {
		return errors.New("pdftocairo not found (RELATEX_PDFTOCAIRO, PATH)")
	}
	cmd := overload.CommandContext(ctx, tool, arguments...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("pdftocairo timed out after %s", cropTimeout)
		}
		return fmt.Errorf("pdftocairo: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// Crops is the part of the export's PDF each item concerns, from the conversion's source map
// (words with a page, a box in points and their source lines): at most MaxCrops, in item order,
// the items without a box left out. product is the conversion's product directory, holding the
// export's ordinary PDF.
func Crops(paper Paper, items []Item, product string) ([]Crop, error) {
	sm, err := resolveCropSourceMap(paper)
	if err != nil {
		return nil, err
	}
	crops := CropBoxesTyped(sm, items)
	if len(crops) == 0 {
		return nil, nil
	}
	pdf, err := exportPDF(product)
	if err != nil {
		return nil, err
	}
	for index := range crops {
		crops[index].pdf = pdf
	}
	return crops, nil
}

// RenderCrops writes each crop's PNG under destination with renderer.
func RenderCrops(crops []Crop, destination string, renderer Renderer) (int, error) {
	if len(crops) == 0 {
		return 0, nil
	}
	if err := os.MkdirAll(destination, 0o755); err != nil {
		return 0, err
	}
	for _, crop := range crops {
		output := filepath.Join(destination, crop.PNG)
		if err := renderer.Render(crop.pdf, output, crop.Page, crop.region); err != nil {
			return 0, fmt.Errorf("crop of page %d for item %d: %w", crop.Page, crop.Item+1, err)
		}
	}
	return len(crops), nil
}

// exportPDF is the export's ordinary PDF in the product directory: the one PDF the reader sees.
func exportPDF(product string) (string, error) {
	matches, err := filepath.Glob(filepath.Join(product, "*.pdf"))
	if err != nil {
		return "", err
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("no PDF in the product directory %s; the review page cannot crop the pages", product)
	}
	slices.Sort(matches)
	return matches[0], nil
}

// wordRows indexes source map words by source file and line.
type wordRows map[string]map[int][]sourcemap.Word

// lineIndex is the source map's words by file and source line, in reading order.
func lineIndex(m *sourcemap.Map) wordRows {
	index := wordRows{}
	for _, word := range m.Words {
		for _, origin := range word.Origins {
			first := int(origin.Line)
			last := first
			if origin.EndLine != nil {
				last = int(*origin.EndLine)
			}
			rows := index[origin.File]
			if rows == nil {
				rows = map[int][]sourcemap.Word{}
				index[origin.File] = rows
			}
			for line := first; line <= last; line++ {
				rows[line] = append(rows[line], word)
			}
		}
	}
	return index
}

// pageSizes are the map's page dimensions in points by page number.
func pageSizes(m *sourcemap.Map) map[int]pageSize {
	sizes := make(map[int]pageSize, len(m.Pages))
	for _, page := range m.Pages {
		sizes[int(page.Number)] = pageSize{width: page.Width, height: page.Height}
	}
	return sizes
}

type pageSize struct {
	width, height float64
}

// CropBoxesTyped is the pure typed part of Crops: the items that have a box in the source map,
// padded and clamped to their page, named in order.
func CropBoxesTyped(sourceMap *sourcemap.Map, items []Item) []Crop {
	if sourceMap == nil {
		return nil
	}
	rows, sizes := lineIndex(sourceMap), pageSizes(sourceMap)
	crops := []Crop{}
	for index, item := range items {
		if len(crops) == MaxCrops {
			break
		}
		crop, ok := itemCrop(index, item, rows, sizes)
		if !ok {
			continue
		}
		crop.PNG = fmt.Sprintf("crop-%03d.png", len(crops)+1)
		crops = append(crops, crop)
	}
	return crops
}

// itemCrop is one item's page and padded box: the words of its line, or of its caption below it,
// on the page of the first of them. Language and math items concern the whole document and get none
// (the review page says "document-level").
func itemCrop(index int, item Item, rows wordRows, sizes map[int]pageSize) (Crop, bool) {
	if item.Kind == "language" || item.Kind == "math" {
		return Crop{}, false
	}
	line := item.Line
	if line <= 0 {
		line = item.NoteLine
	}
	if line <= 0 {
		return Crop{}, false
	}
	words := placeWords(rows[item.File], line)
	if len(words) == 0 && item.CropLine > 0 {
		words = placeWords(rows[item.File], item.CropLine)
	}
	if len(words) == 0 {
		return Crop{}, false
	}
	page := int(words[0].Page)
	size, ok := sizes[page]
	if page <= 0 || !ok || size.width <= 0 || size.height <= 0 {
		return Crop{}, false
	}
	box, ok := wordBox(words, page)
	if !ok {
		return Crop{}, false
	}
	box = box.Padded(CropPadding, size.width, size.height)
	return Crop{Item: index, Page: page, Box: box, region: box.Region(CropResolution)}, true
}

// placeWords is the words of an item's line; when the line has none (a command that draws
// nothing itself), the words of the caption below it, as far as the run of lines goes.
func placeWords(rows map[int][]sourcemap.Word, line int) []sourcemap.Word {
	if words := rows[line]; len(words) > 0 {
		return words
	}
	for start := line + 1; start <= line+cropLookahead; start++ {
		if len(rows[start]) == 0 {
			continue
		}
		words := append([]sourcemap.Word{}, rows[start]...)
		for next := start + 1; next < start+cropRun && len(rows[next]) > 0; next++ {
			words = append(words, rows[next]...)
		}
		return words
	}
	return nil
}

// wordBox is the union of the words' boxes on page.
func wordBox(words []sourcemap.Word, page int) (Box, bool) {
	box, found := Box{}, false
	for _, word := range words {
		if int(word.Page) != page {
			continue
		}
		for _, value := range word.Boxes {
			one, ok := boxOf(value)
			if !ok {
				continue
			}
			if !found {
				box, found = one, true
				continue
			}
			box = box.Union(one)
		}
	}
	return box, found
}

// boxOf is one [x0, y0, x1, y1] box of the map, when it is finite and ordered.
func boxOf(values []float64) (Box, bool) {
	if len(values) != 4 {
		return Box{}, false
	}
	for _, value := range values {
		if math.IsInf(value, 0) || math.IsNaN(value) {
			return Box{}, false
		}
	}
	box := Box{MinX: values[0], MinY: values[1], MaxX: values[2], MaxY: values[3]}
	if box.MinX > box.MaxX || box.MinY > box.MaxY {
		return Box{}, false
	}
	return box, true
}

// Union is the smallest box holding both.
func (b Box) Union(other Box) Box {
	return Box{MinX: math.Min(b.MinX, other.MinX), MinY: math.Min(b.MinY, other.MinY),
		MaxX: math.Max(b.MaxX, other.MaxX), MaxY: math.Max(b.MaxY, other.MaxY)}
}

// Padded grows the box by pad points on every side and clamps it to the page.
func (b Box) Padded(pad, width, height float64) Box {
	padded := Box{
		MinX: clamp(math.Max(0, b.MinX-pad), width),
		MinY: clamp(math.Max(0, b.MinY-pad), height),
		MaxX: clamp(math.Min(width, b.MaxX+pad), width),
		MaxY: clamp(math.Min(height, b.MaxY+pad), height),
	}
	if padded.MaxX-padded.MinX < 0.5 {
		padded.MaxX = clamp(padded.MinX+0.5, width)
		padded.MinX = clamp(padded.MaxX-0.5, width)
	}
	if padded.MaxY-padded.MinY < 0.5 {
		padded.MaxY = clamp(padded.MinY+0.5, height)
		padded.MinY = clamp(padded.MaxY-0.5, height)
	}
	return padded
}

// Region is the box in pixels at dpi, at least one pixel wide and high.
func (b Box) Region(dpi int) PixelRegion {
	scale := float64(dpi) / 72
	region := PixelRegion{
		X:      max(0, int(math.Floor(b.MinX*scale))),
		Y:      max(0, int(math.Floor(b.MinY*scale))),
		Width:  max(1, int(math.Ceil((b.MaxX-b.MinX)*scale))),
		Height: max(1, int(math.Ceil((b.MaxY-b.MinY)*scale))),
	}
	return region
}

func clamp(value, high float64) float64 {
	return math.Min(math.Max(value, 0), high)
}
