package cli

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/browser"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/overload"
	"github.com/sarielhp/relatex/internal/pageverify"
	"github.com/sarielhp/relatex/internal/pageverify/pagetext"
)

// The pictures of a verification (relatex verify --pictures): of each issue the printed place and the place on the
// web page, one over the other, so that a person or a model judges a book by the places that matter.

const (
	// How many findings of an issue are shown.
	harmfulPictures = 2
	mildPictures    = 1
	// printScale is how many pixels a bp has in a picture, pageScale how many a CSS pixel.
	printScale = 3
	pageScale  = 2
	pointsInch = 72
	// The least and the most of the page that is shown, in bp and in CSS pixels, and the room around a place.
	leastPrintWidth, leastPrintHeight = 260.0, 44.0
	mostPrintHeight                   = 420.0
	leastPageWidth, leastPageHeight   = 500.0, 80.0
	mostPageHeight                    = 800.0
	aroundPlace                       = 16.0
	betweenPictures                   = 12
	picturesIndex                     = "issues.md"
)

// pictured is one finding to look at: its name and, when they are made, the pictures of the two sides.
type pictured struct {
	name          string
	finding       pageverify.Finding
	printed, page image.Image
}

// writePictures writes the pictures and their list into a directory.
func writePictures(directory string, sources verifySources, found []pageverify.Finding) {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		failRuntime("relatex verify: %s", err)
	}
	issues := pageverify.Examples(found, harmfulPictures, mildPictures)
	var all []*pictured
	for _, issue := range issues {
		for index, one := range issue.Examples {
			all = append(all, &pictured{name: fmt.Sprintf("%02d-%s-%d.png", issue.Issue.Number, issue.Issue.Kind, index+1), finding: one})
		}
	}
	if err := photograph(directory, sources, all); err != nil {
		failRuntime("relatex verify: the pictures were not made: %s", err)
	}
	made := map[string]bool{}
	for _, one := range all {
		both := stacked(one.printed, one.page)
		if both == nil {
			continue
		}
		if err := writePNG(filepath.Join(directory, one.name), both); err != nil {
			failRuntime("relatex verify: %s", err)
		}
		made[one.name] = true
	}
	if err := os.WriteFile(filepath.Join(directory, picturesIndex), []byte(picturesList(sources.product, issues, made)), 0o600); err != nil {
		failRuntime("relatex verify: %s", err)
	}
}

// picturesList names the pictures of each issue.
func picturesList(product string, issues []pageverify.Shown, made map[string]bool) string {
	var text strings.Builder
	fmt.Fprintf(&text, "# Findings of %s\n\nEach picture shows the printed place over the same place of the web page, a grey bar between them; "+
		"one side is missing where its place is not known.\n", product)
	for _, shown := range issues {
		issue := shown.Issue
		half := "mild"
		if issue.Harmful {
			half = "harmful"
		}
		fmt.Fprintf(&text, "\n## %d. %s, %s, %d times\n\n%s\n\n", issue.Number, issue.Kind, half, issue.Count, issue.Text)
		for index, one := range shown.Examples {
			name := fmt.Sprintf("%02d-%s-%d.png", issue.Number, issue.Kind, index+1)
			if !made[name] {
				name = "no picture"
			}
			fmt.Fprintf(&text, "- %s: %s: %s\n", name, one.Where(), one.Text)
		}
	}
	return text.String()
}

func photograph(directory string, sources verifySources, all []*pictured) error {
	if len(all) == 0 {
		return nil
	}
	if err := photographPrint(directory, sources.pdf, all); err != nil {
		return err
	}
	font := strings.TrimSpace(command.Capture(command.TeXLiveProgram("kpsewhich"), "latinmodern-math.otf"))
	_, _, err := browser.Inspect(sources.page, font, browser.Step{Width: pagetext.Width, Expression: "'done'", Prepare: func(tab browser.Tab) error {
		for _, one := range all {
			if err := photographPage(tab, one); err != nil {
				return err
			}
		}
		return nil
	}})
	return err
}

// photographPrint draws the printed pages that are needed, once each, and cuts the places out of them.
func photographPrint(directory, pdf string, all []*pictured) error {
	byPage := map[int][]*pictured{}
	var pages []string
	for _, one := range all {
		spot := one.finding.InPrint
		if spot == nil {
			continue
		}
		if byPage[spot.Page] == nil {
			pages = append(pages, strconv.Itoa(spot.Page))
		}
		byPage[spot.Page] = append(byPage[spot.Page], one)
	}
	if len(pages) == 0 {
		return nil
	}
	drawn, err := os.MkdirTemp(directory, "pages-")
	if err != nil {
		return fmt.Errorf("draw the printed pages: %w", err)
	}
	defer func() { _ = os.RemoveAll(drawn) }()
	arguments := command.MutoolDrawCommand(command.Resolve("mutool"), "-r", strconv.Itoa(printScale*pointsInch), "-o", filepath.Join(drawn, "%d.png"), pdf, strings.Join(pages, ","))
	process := overload.Command(arguments[0], arguments[1:]...)
	process.Env = command.Environment(nil)
	// mutool reports failure after content it could not read, with the page drawn: a page that is missing is told below.
	drawError := process.Run()
	for page, own := range byPage {
		whole, err := readPNG(filepath.Join(drawn, strconv.Itoa(page)+".png"))
		if err != nil {
			return fmt.Errorf("draw page %d of the PDF: %w", page, firstError(drawError, err))
		}
		size := whole.Bounds()
		for _, one := range own {
			view := roomAround(*one.finding.InPrint, leastPrintWidth, leastPrintHeight, mostPrintHeight, float64(size.Dx())/printScale)
			one.printed = cutOut(whole, view, printScale)
		}
	}
	return nil
}

func firstError(first, second error) error {
	if first != nil {
		return first
	}
	return second
}

// photographPage takes the picture of the finding's place on the web page: its element, or the place it names.
func photographPage(tab browser.Tab, one *pictured) error {
	spot := one.finding.OnWeb
	if one.finding.ID != "" {
		found, err := elementSpot(tab, one.finding.ID)
		if err != nil {
			return err
		}
		spot = found
	}
	if spot == nil {
		return nil
	}
	view := roomAround(*spot, leastPageWidth, leastPageHeight, mostPageHeight, pagetext.Width)
	picture, err := tab.Picture(int(view.Left), int(view.Top), int(view.Right-view.Left), int(view.Bottom-view.Top), pageScale, true)
	if err != nil {
		return err
	}
	one.page, err = png.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(picture)))
	if err != nil {
		return fmt.Errorf("read the picture of the web page: %w", err)
	}
	return nil
}

// elementSpot is the box of an element of the page, nil when nothing of it is drawn.
func elementSpot(tab browser.Tab, id string) (*pageverify.Spot, error) {
	quoted, err := json.Marshal(id)
	if err != nil {
		return nil, fmt.Errorf("name the element: %w", err)
	}
	value, err := tab.Evaluate("(id => { const box = document.getElementById(id)?.getBoundingClientRect(); return JSON.stringify(box && box.width && box.height ? " +
		"{left: box.left + scrollX, top: box.top + scrollY, right: box.right + scrollX, bottom: box.bottom + scrollY} : null); })(" + string(quoted) + ")")
	if err != nil {
		return nil, err
	}
	text, _ := value.(string)
	var spot *pageverify.Spot
	if err := json.Unmarshal([]byte(text), &spot); err != nil {
		return nil, fmt.Errorf("read the place of an element: %w", err)
	}
	return spot, nil
}

// roomAround is a place with room around it, at least so wide and high, on a page of a width.
func roomAround(spot pageverify.Spot, leastWidth, leastHeight, mostHeight, width float64) pageverify.Spot {
	left, right := grown(spot.Left-aroundPlace, spot.Right+aroundPlace, leastWidth)
	top, bottom := grown(spot.Top-aroundPlace, spot.Bottom+aroundPlace, leastHeight)
	if right > width {
		left, right = left-(right-width), width
	}
	left, top = max(left, 0), max(top, 0)
	return pageverify.Spot{Page: spot.Page, Left: left, Top: top, Right: max(right, left+1), Bottom: max(min(bottom, top+mostHeight), top+1)}
}

func grown(from, to, least float64) (first, last float64) {
	if more := least - (to - from); more > 0 {
		half := float64(more / 2)
		return from - half, to + half
	}
	return from, to
}

func cutOut(whole image.Image, view pageverify.Spot, scale float64) image.Image {
	part := image.Rect(int(view.Left*scale), int(view.Top*scale), int(view.Right*scale), int(view.Bottom*scale)).Intersect(whole.Bounds())
	cut := image.NewRGBA(image.Rect(0, 0, part.Dx(), part.Dy()))
	draw.Draw(cut, cut.Bounds(), whole, part.Min, draw.Src)
	return cut
}

// stacked is the pictures one under the other with a grey bar between; nil when there is none.
func stacked(sides ...image.Image) image.Image {
	sides = slices.DeleteFunc(sides, func(side image.Image) bool { return side == nil || side.Bounds().Empty() })
	if len(sides) == 0 {
		return nil
	}
	width, height := 0, (len(sides)-1)*betweenPictures
	for _, side := range sides {
		width, height = max(width, side.Bounds().Dx()), height+side.Bounds().Dy()
	}
	whole := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(whole, whole.Bounds(), image.NewUniform(color.Gray{Y: 0x80}), image.Point{}, draw.Src)
	down := 0
	for _, side := range sides {
		draw.Draw(whole, image.Rect(0, down, side.Bounds().Dx(), down+side.Bounds().Dy()), side, side.Bounds().Min, draw.Src)
		down += side.Bounds().Dy() + betweenPictures
	}
	return whole
}

func readPNG(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return png.Decode(file)
}

func writePNG(path string, picture image.Image) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(file, picture); err != nil {
		_ = file.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	return file.Close()
}
