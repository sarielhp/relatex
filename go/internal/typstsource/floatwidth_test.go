package typstsource

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func headWords(line int, x float64, texts ...string) []layoutWord {
	words := []layoutWord{}
	for _, text := range texts {
		words = append(words, layoutWord{Text: text, Line: line, Boxes: [][]float64{{x, 100, x + 30, 108}}})
		x += 35
	}
	return words
}

// papers2/0349: Fig. 4's caption line runs from the left margin across the gutter (a figure*), Fig. 2's
// stays in the left column, and a prose line starting "Figure 5 shows" stays in the right one.
func TestWideCaptionHeadsReadTheGutter(t *testing.T) {
	setup := pageSetup{width: 595.28, height: 841.89, left: 45, right: 45, top: 90, bottom: 90, columns: 2, gutter: 12}
	words := headWords(1, 45, "Figure", "4.", "This", "figure", "shows", "the", "different", "components", "of", "the", "inverse")
	words = append(words, headWords(2, 45, "Figure", "2.", "The", "model")...)
	words = append(words, headWords(3, 320, "Figure", "5", "shows", "the", "fit")...)
	words = append(words, headWords(4, 45, "TABLE", "II", "across", "both", "the", "columns", "of", "the", "page")...)
	page := wirePage(layoutPageWire{Width: 595.28, Height: 841.89, Words: words})
	wide := wideCaptionHeads(page.Heads, setup)
	if wide != "|Figure 4||Table II|" {
		t.Fatalf("wide heads = %q, want Figure 4 and Table II", wide)
	}
	if wideCaptionHeads(page.Heads, pageSetup{columns: 1}) != "" {
		t.Fatal("a one-column setup has no wide heads")
	}
	head := "Figure 4"
	other := "Figure 2"
	e := &exporter{page: setup, nodes: map[string]*paperdoc.Node{
		"c4": {ID: "c4", Type: "float_caption", Semantics: &paperdoc.Semantics{PrintedHead: &head}},
		"c2": {ID: "c2", Type: "float_caption", Semantics: &paperdoc.Semantics{PrintedHead: &other}},
	}}
	e.page.wideHeads = wide
	if !e.wideByCaption(&paperdoc.Node{ID: "f4", Children: []string{"c4"}}) {
		t.Error("Fig. 4 should be wide")
	}
	if e.wideByCaption(&paperdoc.Node{ID: "f2", Children: []string{"c2"}}) {
		t.Error("Fig. 2 is a column float")
	}
}

// writeLayoutPart writes one layout part file (two-column letter pages, the word boxes
// of twoColumnPage plus one page's extra words) and returns its bundle part reference.
func writeLayoutPart(t *testing.T, directory string, first, last int, extra func(page int) []layoutWord) map[string]any {
	t.Helper()
	pages := []layoutPageWire{}
	for page := first; page <= last; page++ {
		wire := layoutPageWire{Width: 612, Height: 792}
		for _, box := range twoColumnPage().Boxes {
			wire.Words = append(wire.Words, layoutWord{Boxes: [][]float64{{box[0], box[1], box[2], box[3]}}})
		}
		if extra != nil {
			wire.Words = append(wire.Words, extra(page)...)
		}
		pages = append(pages, wire)
	}
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	if err := json.NewEncoder(gz).Encode(map[string]any{"pages": pages}); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("pages-%04d-%04d.json.gz", first, last)
	if err := os.MkdirAll(filepath.Join(directory, "layout"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "layout", name), buffer.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return map[string]any{"file": "layout/" + name}
}

// papers6/0721: Figure 7's caption is on page 19, in the second layout part
// (pages 16-19); reading only the first part (pages 1-15) missed it and set the
// figure* as a column float. Every part's heads are read, the first part's pages
// stay the page-setup sample, and a missing later part costs no heads but no failure.
func TestLayoutPartsWideHeadOnLaterPage(t *testing.T) {
	directory := t.TempDir()
	first := writeLayoutPart(t, directory, 1, 15, nil)
	second := writeLayoutPart(t, directory, 16, 19, func(page int) []layoutWord {
		if page != 19 {
			return nil
		}
		return headWords(1, 231, "Figure", "7.", "H2O", "results", "on", "environments", "and", "agents")
	})
	third := writeLayoutPart(t, directory, 20, 20, nil)
	layout := map[string]any{"directory": directory, "parts": []any{first, second, third,
		map[string]any{"file": "layout/pages-0021-0021.json.gz"}}}
	data := layoutPages(layout)
	if len(data.first) != 15 {
		t.Fatalf("first part = %d pages, want 15 (the page-setup sample is the first part)", len(data.first))
	}
	setup := derivePageSetup(nil, data)
	if setup.columns != 2 {
		t.Fatalf("setup = %+v, want the two-column derivation from the first part", setup)
	}
	if !strings.Contains(setup.wideHeads, "|Figure 7|") {
		t.Errorf("wide heads = %q, want Figure 7 from page 19 in the second part", setup.wideHeads)
	}
	head := "Figure 7"
	e := &exporter{page: setup, nodes: map[string]*paperdoc.Node{
		"c7": {ID: "c7", Type: "float_caption", Semantics: &paperdoc.Semantics{PrintedHead: &head}},
	}}
	if !e.wideByCaption(&paperdoc.Node{ID: "f7", Children: []string{"c7"}}) {
		t.Error("Fig. 7 should be wide by its caption on page 19")
	}
	if options := e.wideFloatOptions(&paperdoc.Node{ID: "f7", Children: []string{"c7"}}); !strings.Contains(options, "parent") {
		t.Errorf("wide float options = %q, want a parent-scope placement", options)
	}
	// An unreadable first part still yields no layout at all.
	broken := layoutPages(map[string]any{"directory": directory, "parts": []any{
		map[string]any{"file": "layout/pages-0099-0099.json.gz"}, second}})
	if len(broken.first) != 0 || len(broken.heads) != 0 {
		t.Errorf("unreadable first part = %+v, want no layout", broken)
	}
}
