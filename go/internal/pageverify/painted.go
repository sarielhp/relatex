package pageverify

import (
	_ "embed" // for the script
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The ink of the stretched accents of a page, read from pictures of the page painted with these accents alone
// (painted_accents.js). The places are kept in the page (window.relatexPainted), where the script of the
// formulas takes them.

//go:embed painted_accents.js
var paintedScript string

const (
	// The tallest and the widest picture, in the page's pixels.
	paintTallest = 900
	paintWidest  = 4000
	// Accents further apart than this, up or down, are not in one picture.
	paintFar = 200.0
)

// pictureClip is a part of the page to take a picture of, in its pixels.
type pictureClip struct{ X, Y, Width, Height int }

// Painter is the page in a browser, as painting the accents needs it.
type Painter interface {
	// Evaluate gives the value of an expression; a promise is waited for.
	Evaluate(expression string) (any, error)
	// Magnify shows the page so many times as large.
	Magnify(times int) error
	// Picture is a PNG of a part of the page in base64; beyond: the part reaches outside the window.
	Picture(x, y, width, height, scale int, beyond bool) (string, error)
}

// left, right, top and bottom of an accent and its base
type accentBox [4]float64

// painting is one way of taking the pictures: how many times as large the page is shown, and the picture is taken of it.
type painting struct {
	page          Painter
	larger, scale int
	lines         bool
}

// PaintAccents measures the ink of the page's stretched accents, and of the lines of its fractions and roots, for Expression to read. A line is
// painted on whole pixels, up to one from its place, which is most of the room between a root and its letters: so the page is shown larger for them.
func PaintAccents(page Painter) error {
	if err := (painting{page: page, larger: 1, scale: 2}).paint(); err != nil {
		return err
	}
	return painting{page: page, larger: 4, scale: 1, lines: true}.paint()
}

func (p painting) paint() (err error) {
	defer func() {
		_, done := p.page.Evaluate("window.relatexPaintedDone ? window.relatexPaintedDone() : true")
		if p.larger > 1 {
			done = errors.Join(done, p.page.Magnify(1))
		}
		err = errors.Join(err, done)
	}()
	if p.larger > 1 {
		if err = p.page.Magnify(p.larger); err != nil {
			return err
		}
	}
	text, err := p.page.Evaluate("JSON.stringify((" + strings.TrimSpace(paintedScript) + ")(" + strconv.FormatBool(p.lines) + "))")
	if err != nil {
		return err
	}
	written, _ := text.(string)
	var boxes []accentBox
	if err := json.Unmarshal([]byte(written), &boxes); err != nil {
		return fmt.Errorf("read the places of the page's accents: %w", err)
	}
	for _, band := range bands(boxes) {
		if err := p.readBand(boxes, band[0], band[1]); err != nil {
			return err
		}
	}
	return nil
}

// bands are the accents in the order of the page, in runs that fit in one picture: first, and after the last.
func bands(boxes []accentBox) [][2]int {
	var found [][2]int
	start := 0
	for index := 1; index <= len(boxes); index++ {
		if index == len(boxes) || math.Abs(boxes[index][2]-boxes[index-1][3]) > paintFar {
			found = append(found, splitBand(boxes, start, index)...)
			start = index
		}
	}
	return found
}

func splitBand(boxes []accentBox, from, to int) [][2]int {
	top, bottom := math.Inf(1), math.Inf(-1)
	for _, own := range boxes[from:to] {
		top, bottom = min(top, own[2]), max(bottom, own[3])
	}
	if bottom-top <= paintTallest || to-from == 1 {
		return [][2]int{{from, to}}
	}
	middle := from + (to-from+1)/2
	return append(splitBand(boxes, from, middle), splitBand(boxes, middle, to)...)
}

func (p painting) readBand(boxes []accentBox, from, to int) error {
	left, top, right, bottom := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, own := range boxes[from:to] {
		left, right, top, bottom = min(left, own[0]), max(right, own[1]), min(top, own[2]), max(bottom, own[3])
	}
	clip := pictureClip{X: max(int(math.Floor(left)), 0), Y: max(int(math.Floor(top)), 0)}
	clip.Width = min(max(int(math.Ceil(right))-clip.X, 1), paintWidest)
	clip.Height = min(max(int(math.Ceil(bottom))-clip.Y, 1), paintTallest)
	sizes, err := p.page.Evaluate("new Promise(done => { scrollTo({left: 0, top: " + strconv.Itoa(clip.Y*p.larger) + ", behavior: 'instant'});" +
		// The picture is taken when the scrolled page has been painted.
		" requestAnimationFrame(() => requestAnimationFrame(() => done(JSON.stringify([innerWidth, innerHeight])))); })")
	if err != nil {
		return err
	}
	written, _ := sizes.(string)
	var window [2]int
	if readErr := json.Unmarshal([]byte(written), &window); readErr != nil {
		return fmt.Errorf("read the size of the window: %w", readErr)
	}
	// A picture of what is in the window is taken eight times as fast.
	picture, err := p.page.Picture(clip.X*p.larger, clip.Y*p.larger, clip.Width*p.larger, clip.Height*p.larger, p.scale,
		(clip.X+clip.Width)*p.larger > window[0] || clip.Height*p.larger > window[1])
	if err != nil {
		return err
	}
	done, err := p.page.Evaluate(fmt.Sprintf("relatexReadInk('%s',%d,%d,%d,%d,%d)", picture, from, to, clip.X, clip.Y, p.larger*p.scale))
	if err == nil && done != true {
		err = errors.New("the accents of the page could not be read")
	}
	return err
}
