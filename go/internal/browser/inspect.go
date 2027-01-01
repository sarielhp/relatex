package browser

import (
	"encoding/base64"
	"fmt"
	"os"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/ojson"
)

// Step is one script of an inspection: Expression gives a string; Width, when set, is the width of window the
// page is given before it.
type Step struct {
	Width int
	// Prepare, when set, works on the page before the expression is read.
	Prepare    func(Tab) error
	Expression string
}

// Inspect opens the index.html of the directory root, gives it the math font of fontFile as "Latin Modern
// Math" (the first math font of the page's stylesheet, which a reader's machine may have and that of the
// browser may not), and returns what the steps' expressions evaluate to, one browser and one page for all. A
// browser that cannot be reached is an error; it says nothing about the page beyond that.
func Inspect(root, fontFile string, steps ...Step) ([]string, Session, error) {
	font, err := os.ReadFile(fontFile)
	if err != nil {
		return nil, Session{}, fmt.Errorf("read the page's math font: %w", err)
	}
	load, err := mathFontScript(font)
	if err != nil {
		return nil, Session{}, err
	}
	return withPage(root, func(b *connection) []string {
		b.goTo(pageURL("index.html"))
		loaded := b.page("Runtime.evaluate", ojson.Object{{"expression", load}, {"awaitPromise", true}, {"returnByValue", true}})
		if value := checked(evaluatedValue(loaded)); value != true {
			fail("The page's math font could not be used")
		}
		texts := make([]string, len(steps))
		for index, step := range steps {
			if step.Width > 0 {
				b.page("Emulation.setDeviceMetricsOverride", ojson.Object{{"width", int64(step.Width)}, {"height", int64(1000)},
					{"deviceScaleFactor", int64(1)}, {"mobile", false}})
			}
			if step.Prepare != nil {
				checked(true, step.Prepare(Tab{b}))
			}
			text, ok := b.evaluate(step.Expression).(string)
			if !ok {
				fail("The page's script returned no text")
			}
			texts[index] = text
		}
		return texts
	})
}

// Tab is the page of an inspection, for a step that does more than read it.
type Tab struct{ browser *connection }

// Evaluate gives the value of an expression; a promise is waited for.
func (t Tab) Evaluate(expression string) (any, error) {
	return evaluatedValue(t.browser.page("Runtime.evaluate", ojson.Object{{"expression", expression}, {"awaitPromise", true}, {"returnByValue", true}}))
}

// Magnify shows the page so many times as large in a window as many times as large, so that it is laid out as it was. A browser sets the
// lines of formulas on whole pixels of the page: the larger it is shown, the nearer to their places.
func (t Tab) Magnify(times int) error {
	t.browser.page("Emulation.setDeviceMetricsOverride", ojson.Object{{"width", int64(1200 * times)}, {"height", int64(1000 * times)},
		{"deviceScaleFactor", int64(1)}, {"mobile", false}})
	_, err := t.Evaluate(fmt.Sprintf("document.documentElement.style.zoom = %d === 1 ? '' : '%d'", times, times))
	return err
}

// Picture is a PNG of a part of the page in base64.
func (t Tab) Picture(x, y, width, height, scale int, beyond bool) (string, error) {
	clip := ojson.Object{{"x", int64(x)}, {"y", int64(y)}, {"width", int64(width)}, {"height", int64(height)}, {"scale", int64(scale)}}
	result := cdpFields(t.browser.page("Page.captureScreenshot",
		ojson.Object{{"format", "png"}, {"captureBeyondViewport", beyond}, {"clip", clip}}))
	return result("data").stringValue(), nil
}

func mathFontScript(font []byte) (string, error) {
	source, err := canonjson.Marshal(base64.StdEncoding.EncodeToString(font))
	if err != nil {
		return "", fmt.Errorf("encode the page's math font: %w", err)
	}
	return `(async source => {
  const bytes = Uint8Array.from(atob(source), letter => letter.charCodeAt(0));
  const face = await new FontFace('Latin Modern Math', bytes).load();
  document.fonts.add(face);
  // A font is loaded when first used: load the page's own now, or its signs move while they are read.
  await Promise.all([...document.fonts].map(own => own.load().catch(() => null)));
  await document.fonts.ready;
  return true;
})(` + string(source) + `)`, nil
}
