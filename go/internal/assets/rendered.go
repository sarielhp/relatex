package assets

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/diagnostics"
)

// spPerBP is RenderedGraphics::SP_PER_BP (a literal, as in Ruby).
const spPerBP = 65_781.76

var (
	pageSize     = regexp.MustCompile(`(?m)^Page\s+(\d+) size:\s+([\d.]+) x ([\d.]+) pts`)
	pageRotation = regexp.MustCompile(`(?m)^Page\s+(\d+) rot:\s+(-?\d+)`)
)

// ApplyRendered is RenderedGraphics.apply!: each rendered graphic is cropped out of the
// reference PDF and its reading span becomes an ordinary PDF image, in place. It returns
// the cropped PDFs by reading filename.
func ApplyRendered(reading map[string]any, pdf string, diags *diagnostics.Diagnostics) map[string][]byte {
	files, _ := CropRendered(reading, pdf, nil, diags)
	return files
}

// CropRendered is ApplyRendered that also returns each cropped picture's page and box, by reading
// filename in reading order: the tagged PDF finds the picture's painting there (glyphowner.Picture). glyphs tells the
// text around the pictures from their own (neighbourink.go); nil: nothing is known of it.
func CropRendered(reading map[string]any, pdf string, glyphs PageGlyphs, diags *diagnostics.Diagnostics) (map[string][]byte, map[string][]DrawnPicture) {
	files, pictures := map[string][]byte{}, map[string][]DrawnPicture{}
	spans := applyOrcid(decodeRenderedSpans(reading), files)
	if len(spans) == 0 {
		return files, pictures
	}
	pages := make([]int64, len(spans))
	for index, span := range spans {
		pages[index] = span.requirePage()
	}
	sizes := pageSizes(pdf, pages)
	directory := command.Scratch("rendered-graphics-")
	boxes := make([][4]int64, len(spans))
	unturned := make([][4]int64, len(spans))
	for index, span := range spans {
		page := pages[index]
		size, ok := sizes[page]
		if !ok {
			lookupFail("key not found: %d", page)
		}
		boxes[index] = shownCropBox(span.requireRegionFloat(), size)
		unturned[index] = cropBox(span.requireRegionFloat(), size.height)
	}
	sources := cutSources(pdf, pages, unturned, sizes, glyphs, directory)
	// Each crop is a pdftocairo and a qpdf run on its own files: they run side by side, and the first
	// failing crop in order is the one raised.
	crops := make([][]byte, len(spans))
	printed := make([]string, len(spans))
	failures := make([]any, len(spans))
	limit := make(chan struct{}, runtime.NumCPU())
	var group sync.WaitGroup
	for index, span := range spans {
		group.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			defer func() { failures[index] = recover() }()
			landscape := sizes[pages[index]].landscape()
			crops[index] = crop(sources[index].pdf, sources[index].page, span.requireID(), boxes[index], landscape, directory)
			if sources[index].pdf != pdf {
				printed[index] = hexDigest(crop(pdf, pages[index], span.requireID()+"-printed", boxes[index], landscape, directory))
			}
		})
	}
	group.Wait()
	for _, failure := range failures {
		if failure != nil {
			panic(failure)
		}
	}
	for index, span := range spans {
		data := crops[index]
		page := pages[index]
		size := sizes[page]
		box := boxes[index]
		_, depth := span.requireRegionAndDepth()
		// The baseline keeps its distance from the box bottom; rounding outward lowers the crop.
		lowered := shownLowered(span.requireRegionFloat(), size)
		if lowered < 0 { // its foot is below the page, and so may its baseline be: it stands on the line
			lowered = max(lowered, -depth)
		}
		placement := renderedPlacement(box[2], box[3], depth+lowered)
		placementID, _ := placement["id"].(string)
		drawn := DrawnPicture{Page: int(page), Box: pictureBox(span.requireRegionFloat(), size), PlacementID: placementID, Printed: printed[index]}
		name := span.replaceWithRendered(data, placement)
		files[name], pictures[name] = data, append(pictures[name], drawn)
	}
	diags.Add("figure.rendered_from_pdf", fmt.Sprintf("%d figure(s) without an inspectable source rendered from the PDF", len(spans)), nil)
	return files, pictures
}

// pictureBox is a drawn picture's region (left, bottom, right, top in sp from the page's lower-left
// corner) as left, top, right, bottom in bp from the shown page's top-left corner, to the hundredth: where the
// tagged PDF's route 2 finds its painting (glyphowner.Picture).
func pictureBox(region [4]float64, page pageBox) [4]float64 {
	shown := shownRect(page.userBox(), page.rotation, regionRect(region))
	round := func(value float64) float64 { return math.Round(value*100) / 100 }
	return [4]float64{round(shown[0]), round(shown[1]), round(shown[2]), round(shown[3])}
}

// DrawnPicture is a rendered graphic's page and box (left, top, right, bottom in bp from the
// shown page's top-left corner). PlacementID is the id of the media placement this placement of the
// picture displays under (its display SVG's placement), so a display can be matched to the
// placement whose annotations it carries. Printed is the SHA-256 of the same cut with the text around the picture
// in it, "" where none was taken out.
type DrawnPicture struct {
	Page        int
	Box         [4]float64
	PlacementID string
	Printed     string
}

// pageBox is a page's size and rotation in bp, as pdfinfo prints them.
type pageBox struct {
	width, height float64
	rotation      int
}

// userBox is the page box in PDF user space, bottom-left origin.
func (box pageBox) userBox() [4]float64 {
	return [4]float64{0, 0, box.width, box.height}
}

// shown is the page's width and height as displayed after its rotation.
func (box pageBox) shown() (float64, float64) {
	if box.rotation%180 != 0 {
		return box.height, box.width
	}
	return box.width, box.height
}

// landscape: pdftocairo turns the paper of a page wider than tall as shown, so a crop of such a page names
// its paper height first.
func (box pageBox) landscape() bool {
	width, height := box.shown()
	return width > height
}

func pageSizes(pdf string, pages []int64) map[int64]pageBox {
	tool := command.Resolve("pdfinfo")
	if tool == "" {
		fail("Rendered figures require pdfinfo")
	}
	first, last := pages[0], pages[0]
	for _, page := range pages {
		first, last = min(first, page), max(last, page)
	}
	output := command.Capture(tool, "-f", strconv.FormatInt(first, 10), "-l", strconv.FormatInt(last, 10), pdf)
	sizes := map[int64]pageBox{}
	for _, match := range pageSize.FindAllStringSubmatch(output, -1) {
		page, _ := strconv.ParseInt(match[1], 10, 64)
		width, widthErr := strconv.ParseFloat(match[2], 64)
		height, err := strconv.ParseFloat(match[3], 64)
		if err != nil || widthErr != nil {
			fail("invalid value for Float(): %q", match[0])
		}
		sizes[page] = pageBox{width: width, height: height}
	}
	for _, match := range pageRotation.FindAllStringSubmatch(output, -1) {
		page, _ := strconv.ParseInt(match[1], 10, 64)
		degrees, err := strconv.Atoi(match[2])
		if err != nil {
			fail("invalid value for Integer(): %q", match[0])
		}
		box, found := sizes[page]
		if !found {
			continue
		}
		box.rotation = normalizeRotation(degrees)
		sizes[page] = box
	}
	return sizes
}

// regionRect is a region (left, bottom, right, top in sp) as bp in PDF user space.
func regionRect(region [4]float64) [4]float64 {
	return [4]float64{region[0] / spPerBP, region[1] / spPerBP, region[2] / spPerBP, region[3] / spPerBP}
}

// cropBox is the unturned box in bp, rounded outward to whole points (pdftocairo takes integers).
func cropBox(region [4]float64, pageHeight float64) [4]int64 {
	left := region[0] / spPerBP
	bottom := region[1] / spPerBP
	right := region[2] / spPerBP
	top := region[3] / spPerBP
	x := int64(math.Floor(left))
	y := int64(math.Floor(pageHeight - top))
	return [4]int64{x, y, max(int64(math.Ceil(right))-x, 1), max(int64(math.Ceil(pageHeight-bottom))-y, 1)}
}

// shownCropBox is the box in bp of the page as pdftocairo cuts it (turned by the page's rotation),
// rounded outward to whole points: what the page shows of it.
func shownCropBox(region [4]float64, page pageBox) [4]int64 {
	shown := onPage(shownRect(page.userBox(), page.rotation, regionRect(region)), page)
	x := int64(math.Floor(shown[0]))
	y := int64(math.Floor(shown[1]))
	return [4]int64{x, y, max(int64(math.Ceil(shown[2]))-x, 1), max(int64(math.Ceil(shown[3]))-y, 1)}
}

// onPage is the part of a box in the shown frame that is on the page, the whole box where none is. A picture with an empty part
// below the page (a point far below its drawing) was cut with that part above the drawing: pdftocairo sets a cut that leaves
// the page at its foot (slides/0016).
func onPage(shown [4]float64, page pageBox) [4]float64 {
	width, height := page.shown()
	cut := [4]float64{max(shown[0], 0), max(shown[1], 0), shown[2], shown[3]}
	if math.Ceil(cut[2]) > math.Ceil(width) {
		cut[2] = math.Floor(width)
	}
	if math.Ceil(cut[3]) > math.Ceil(height) {
		cut[3] = math.Floor(height)
	}
	if cut[2]-cut[0] < 1 || cut[3]-cut[1] < 1 {
		return shown
	}
	return cut
}

// shownLowered is how far the rounded-outward crop reaches below its region in the shown frame, in sp: less than nothing where the
// region leaves the page at its foot.
func shownLowered(region [4]float64, page pageBox) int64 {
	shown := shownRect(page.userBox(), page.rotation, regionRect(region))
	return int64(math.Round((math.Ceil(onPage(shown, page)[3]) - shown[3]) * spPerBP))
}

func crop(pdf string, pageNum int64, id string, box [4]int64, landscape bool, directory string) []byte {
	tool := command.Resolve("pdftocairo")
	if tool == "" {
		fail("Rendered figures require pdftocairo")
	}
	page := strconv.FormatInt(pageNum, 10)
	name := id + ".pdf"
	number := func(value int64) string { return strconv.FormatInt(value, 10) }
	paperWidth, paperHeight := box[2], box[3]
	if landscape {
		paperWidth, paperHeight = paperHeight, paperWidth
	}
	args := []string{tool, "-pdf", "-f", page, "-l", page, "-x", number(box[0]), "-y", number(box[1]), "-W", number(box[2]),
		"-H", number(box[3]), "-paperw", number(paperWidth), "-paperh", number(paperHeight), "-nocenter", "-noshrink", pdf, name}
	stage := decodeStage(command.Run(args, directory, filepath.Join(directory, id+".log"), 120*time.Second, nil))
	path := filepath.Join(directory, name)
	info, err := os.Stat(path)
	if !stage.exited(0) || err != nil || !info.Mode().IsRegular() {
		fail("Figure crop from the PDF failed")
	}
	data, err := os.ReadFile(normalizedCrop(path, directory, id))
	if err != nil {
		fail("%v", err)
	}
	return data
}

// normalizedCrop: Cairo writes the crop with its creation date and a random file ID; without
// them, and with an ID derived from the content, the crop is the same bytes in every run.
func normalizedCrop(path, directory, id string) string {
	tool := command.Resolve("qpdf")
	if tool == "" {
		fail("Rendered figures require qpdf")
	}
	output := filepath.Join(directory, id+".normalized.pdf")
	log := filepath.Join(directory, id+".qpdf.log")
	stage := decodeStage(command.Run([]string{tool, "--deterministic-id", "--remove-info", path, output}, directory, log,
		60*time.Second, nil))
	info, err := os.Stat(output)
	if err != nil || !info.Mode().IsRegular() || !normalizationSucceeded(stage, log) {
		fail("Figure crop normalization failed")
	}
	return output
}

// qpdfWarning is one warning line of qpdf; qpdfDuplicateKey is the one warning a Cairo crop
// may draw, since Cairo can list one XObject twice in a resource dictionary
// ("/x7 7 0 R /x7 7 0 R"). qpdf writes the dictionary once and exits 3.
var (
	qpdfWarning      = regexp.MustCompile(`(?m)^WARNING: .*$`)
	qpdfDuplicateKey = regexp.MustCompile(`: dictionary has duplicated key /\S+; last occurrence overrides earlier ones$`)
)

// normalizationSucceeded: qpdf exits 0, or 3 (written with warnings) when every warning is a
// duplicated dictionary key.
func normalizationSucceeded(stage stageInfo, log string) bool {
	if stage.exited(0) {
		return true
	}
	if !stage.exited(3) {
		return false
	}
	text, err := os.ReadFile(log)
	return err == nil && onlyDuplicateKeyWarnings(string(text))
}

func onlyDuplicateKeyWarnings(text string) bool {
	warnings := qpdfWarning.FindAllString(text, -1)
	for _, warning := range warnings {
		// A Windows qpdf ends its lines with CRLF.
		if !qpdfDuplicateKey.MatchString(strings.TrimSuffix(warning, "\r")) {
			return false
		}
	}
	return len(warnings) > 0
}

func renderedPlacement(width, height, depth int64) map[string]any {
	return makePlacement(width, height, roundSP(width), roundSP(height), depth, []any{1.0, 0.0, 0.0, 1.0, 0.0, 0.0})
}
