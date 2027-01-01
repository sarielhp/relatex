package cli

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/browser"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/pageverify"
	"github.com/sarielhp/relatex/internal/pageverify/pagetext"
)

func TestTheRoomAroundAPlace(t *testing.T) {
	small := roomAround(pageverify.Spot{Page: 2, Left: 590, Top: 5, Right: 600, Bottom: 12}, 260, 44, 420, 612)
	if small.Page != 2 || small.Right != 612 || small.Right-small.Left != 260 || small.Top != 0 {
		t.Errorf("at the edge: %+v", small)
	}
	tall := roomAround(pageverify.Spot{Left: 100, Top: 100, Right: 500, Bottom: 5000}, 260, 44, 420, 612)
	if tall.Bottom-tall.Top != 420 || tall.Left != 100-aroundPlace {
		t.Errorf("a tall one: %+v", tall)
	}
}

func TestPicturesStandOneUnderTheOther(t *testing.T) {
	if stacked(nil, nil) != nil {
		t.Error("a picture of nothing")
	}
	both := stacked(image.NewRGBA(image.Rect(0, 0, 30, 10)), nil, image.NewRGBA(image.Rect(0, 0, 20, 5)))
	if both.Bounds() != image.Rect(0, 0, 30, 15+betweenPictures) {
		t.Errorf("%v", both.Bounds())
	}
}

func TestTheListOfPicturesNamesEachIssue(t *testing.T) {
	found := []pageverify.Finding{{Kind: "lost", Text: "«a» is printed and not on the page", Page: 3, Formula: 7, ID: "m"},
		pageverify.TextFinding("scrolls", "a display can be moved", 0)}
	issues := pageverify.Examples(found, harmfulPictures, mildPictures)
	text := picturesList("product", issues, map[string]bool{"01-lost-1.png": true})
	for _, want := range []string{"## 1. lost, harmful, 1 times", "- 01-lost-1.png: page 3, formula 7", "## 2. scrolls, mild", "- no picture: "} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in\n%s", want, text)
		}
	}
}

func TestThePlaceOnTheWebPageIsPhotographed(t *testing.T) {
	if testing.Short() {
		t.Skip("starts local Chromium; runs in full gate")
	}
	if _, err := os.Stat(browser.DefaultBrowser()); err != nil {
		t.Skip("no Chromium")
	}
	t.Setenv(browser.EndpointVariable, "")
	root := t.TempDir()
	page := `<!DOCTYPE html><meta charset=utf-8><main><p style="margin-top:3000px"><b id="m" style="display:inline-block;width:40px;height:20px;background:#f00"></b></p></main>`
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	of := &pictured{finding: pageverify.Finding{ID: "m"}}
	gone, place := &pictured{finding: pageverify.Finding{ID: "gone"}}, &pictured{finding: pageverify.Finding{OnWeb: &pageverify.Spot{Right: 1000, Bottom: 400}}}
	font := strings.TrimSpace(command.Capture(command.TeXLiveProgram("kpsewhich"), "latinmodern-math.otf"))
	_, _, err := browser.Inspect(root, font, browser.Step{Width: pagetext.Width, Expression: "'done'", Prepare: func(tab browser.Tab) error {
		for _, one := range []*pictured{of, gone, place} {
			if err := photographPage(tab, one); err != nil {
				return err
			}
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if gone.page != nil || place.page == nil || place.page.Bounds().Dx() != 1000*pageScale {
		t.Errorf("no element %v, a place %v", gone.page != nil, place.page)
	}
	red := 0
	for x := range of.page.Bounds().Dx() {
		for y := range of.page.Bounds().Dy() {
			if r, g, _, _ := of.page.At(x, y).RGBA(); r > 0xf000 && g < 0x1000 {
				red++
			}
		}
	}
	if red != 40*pageScale*20*pageScale {
		t.Errorf("%d red pixels", red)
	}
}
