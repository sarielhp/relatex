package browser

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/reportclone"
)

// clipScript finds a formula's box in page coordinates, captured at twice its resolution.
const clipScript = `(() => {
  const r = document.getElementById(%s).getBoundingClientRect();
  return {x:r.x+window.scrollX,y:r.y+window.scrollY,width:r.width,height:r.height,scale:2};
})()
`

// Fallback renders retained MathML to PNG for writers that need formula images.
type Fallback struct {
	mu           sync.Mutex // captures share fallback-source/index.html
	document     map[string]any
	directory    string
	resourceRoot string
	render       func(map[string]any) string
	captured     map[string]capturedImage
}

type capturedImage struct{ path, digest string }

func (i capturedImage) record() map[string]any {
	return toCanonMap(capturedImageWire{Path: i.path, SHA256: i.digest, Source: "sanitized retained MathML in sandboxed Chromium", ResolutionScale: 2})
}

// NewFallback snapshots the document used to render the reading page. resourceRoot is the
// repository root, where the accent font is read.
func NewFallback(document map[string]any, directory, resourceRoot string, render func(map[string]any) string) *Fallback {
	return &Fallback{document: reportclone.Clone(document, nil), directory: directory, resourceRoot: resourceRoot,
		render: render, captured: map[string]capturedImage{}}
}

// Capture returns the stored image record, rendering the formula on its first request.
func (f *Fallback) Capture(id string) (_ map[string]any, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = refusalError(v)
		}
	}()
	f.mu.Lock()
	defer f.mu.Unlock()
	if captured, ok := f.captured[id]; ok {
		return captured.record(), nil
	}
	root := filepath.Join(f.directory, "fallback-source")
	refuse(os.MkdirAll(root, 0o755))
	page := filepath.Join(root, "index.html")
	refuse(os.WriteFile(page, []byte(f.render(reportclone.Clone(f.document, nil))), 0o644))
	// The page links its fonts for formulas as files beside it, as the reading page does.
	mathexport.WritePageFonts(f.document, root, f.resourceRoot)
	sum := sha256.Sum256([]byte(id))
	filename := "math-" + hex.EncodeToString(sum[:]) + ".png"
	path := filepath.Join(f.directory, filename)
	image := capture(page, id)
	refuse(os.WriteFile(path, image, 0o644))
	digest := sha256.Sum256(image)
	f.captured[id] = capturedImage{filename, hex.EncodeToString(digest[:])}
	return f.captured[id].record(), nil
}

// capture renders the page on a fresh page of the configured browser and screenshots the
// formula's box; a browser unavailable on every attempt fails the export.
func capture(page, id string) []byte {
	image, _, err := withPage(filepath.Dir(page), func(browser *connection) []byte {
		return screenshot(browser, filepath.Base(page), id)
	})
	refuse(err)
	return image
}

func screenshot(browser *connection, name, id string) []byte {
	browser.goTo(pageURL(name))
	browser.page("Runtime.evaluate", ojson.Object{{"expression", "document.fonts.ready.then(() => true)"}, {"awaitPromise", true}})
	quoted := checked(canonjson.Marshal(id))
	clip, ok := browser.evaluate(strings.Replace(clipScript, "%s", string(quoted), 1)).(ojson.Object)
	if !ok || !positiveNumber(clip.Get("width")) || !positiveNumber(clip.Get("height")) {
		fail("Fallback formula has no rendered geometry")
	}
	result := cdpFields(browser.page("Page.captureScreenshot",
		ojson.Object{{"format", "png"}, {"clip", clip}, {"captureBeyondViewport", true}}))
	return checked(base64.StdEncoding.DecodeString(result("data").stringValue()))
}

func positiveNumber(value any) bool {
	number, ok := numberOf(value)
	return ok && number > 0
}
